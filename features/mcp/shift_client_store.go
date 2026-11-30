package mcp

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/zalando/go-keyring"
)

const (
	shiftKeychainService = "goadmin-mcp shift v1"
	shiftMemoryOnly      = "memory_only"
	shiftKeychainMaxSize = 1024
)

type shiftKeychain struct {
	get    func(service, account string) (string, error)
	set    func(service, account, secret string) error
	remove func(service, account string) error
}

var osShiftKeychain = shiftKeychain{get: keyring.Get, set: keyring.Set, remove: keyring.Delete}

type savedShift struct {
	ID        string    `json:"id,omitempty"`
	ExpiresAt time.Time `json:"expires_at"` //nolint:tagliatelle // Versioned keychain entry.
	Seed      []byte    `json:"seed"`
	// Each bit corresponds to one path in the configured, sorted scope.
	Granted uint32          `json:"granted,omitempty"`
	Pairing *gatewayPairing `json:"pairing,omitempty"`
}

type shiftClientStore struct {
	keychain   shiftKeychain
	account    string
	stderr     io.Writer
	memoryOnly atomic.Bool
}

func (s *shiftClientStore) load() savedShift {
	raw, err := s.keychain.get(shiftKeychainService, s.account)
	if errors.Is(err, keyring.ErrNotFound) {
		return savedShift{}
	}
	if err != nil {
		s.fallback()
		return savedShift{}
	}
	var value savedShift
	if len(raw) > shiftKeychainMaxSize || json.Unmarshal([]byte(raw), &value) != nil ||
		value.ExpiresAt.IsZero() || len(value.Seed) != ed25519.SeedSize {
		return savedShift{}
	}
	if value.Pairing != nil && value.ID == "" && value.Granted == 0 {
		return value
	}
	if value.Pairing == nil && validShiftOpaque(value.ID) && value.Granted != 0 {
		return value
	}
	return savedShift{}
}

func (s *shiftClientStore) discardPairing(secret string) {
	if s.memoryOnly.Load() {
		return
	}
	entry := s.load()
	if entry.Pairing == nil || entry.Pairing.DeviceSecret != secret {
		return
	}
	if err := s.keychain.remove(shiftKeychainService, s.account); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		s.fallback()
	}
}

func (s *shiftClientStore) save(value savedShift) {
	if s.memoryOnly.Load() {
		return
	}
	raw, err := json.Marshal(value)
	if err != nil || len(raw) > shiftKeychainMaxSize || s.keychain.set(shiftKeychainService, s.account, string(raw)) != nil {
		s.fallback()
		return
	}
	// Some native providers invoke a platform helper. Check the resulting entry
	// before telling the operator the shift can survive a client restart.
	stored, err := s.keychain.get(shiftKeychainService, s.account)
	if err != nil || stored != string(raw) {
		s.fallback()
	}
}

func (s *shiftClientStore) fallback() {
	if !s.memoryOnly.Swap(true) && s.stderr != nil {
		_, _ = fmt.Fprintln(s.stderr,
			"goadmin-mcp: OS keychain unavailable. The shift will be lost when this client exits.")
	}
}

func shiftKeychainAccount(origin *url.URL, sortedPaths []string) string {
	scope := canonicalShiftOrigin(origin) + "\x00" + strings.Join(sortedPaths, "\x00")
	hash := sha256.Sum256([]byte(scope))
	return hex.EncodeToString(hash[:])
}
