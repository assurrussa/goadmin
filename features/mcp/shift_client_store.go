package mcp

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gofrs/flock"
	"github.com/zalando/go-keyring"
)

const (
	shiftKeychainService     = "goadmin-mcp shift v1"
	shiftMemoryOnly          = "memory_only"
	shiftKeychainMaxSize     = 1024
	shiftKeychainTimeout     = 2 * time.Second
	shiftKeychainLockTimeout = 20 * time.Second
)

type shiftKeychain struct {
	get    func(service, account string) (string, error)
	set    func(service, account, secret string) error
	remove func(service, account string) error
	lock   func(context.Context, string) (func(), error)
}

var osShiftKeychain = shiftKeychain{get: keyring.Get, set: keyring.Set, remove: keyring.Delete, lock: lockOSShiftKeychain}

type savedShift struct {
	ID        string    `json:"id,omitempty"`
	ExpiresAt time.Time `json:"expires_at"` //nolint:tagliatelle // Versioned keychain entry.
	Seed      []byte    `json:"seed"`
	// Each bit corresponds to one path in the configured, sorted scope.
	Granted uint32          `json:"granted,omitempty"`
	Pairing *gatewayPairing `json:"pairing,omitempty"`
}

func (s savedShift) identity() string {
	if s.Pairing != nil {
		return s.Pairing.DeviceSecret
	}
	return s.ID
}

type shiftClientStore struct {
	keychain   shiftKeychain
	account    string
	stderr     io.Writer
	memoryOnly atomic.Bool
	timeout    time.Duration
}

// A record transaction serializes the read/compare/write sequence, including
// enrollment creation, for all bridge processes with this exact configuration.
type shiftRecord struct {
	store  *shiftClientStore
	unlock func()
}

func (s *shiftClientStore) open(ctx context.Context) (*shiftRecord, error) {
	record := &shiftRecord{store: s}
	if s.memoryOnly.Load() || s.keychain.lock == nil {
		return record, nil
	}
	lockCtx, cancel := context.WithTimeout(ctx, shiftKeychainLockTimeout)
	defer cancel()
	unlock, err := s.keychain.lock(lockCtx, s.account)
	if err != nil {
		// A busy or unavailable lock can mean the OS credential store is
		// still handling an abandoned request. Keep this process memory-only.
		if ctx.Err() != nil {
			return nil, err
		}
		s.fallback()
	}
	record.unlock = unlock
	return record, nil
}

func (r *shiftRecord) close() {
	if r.unlock != nil {
		r.unlock()
		r.unlock = nil
	}
}

func lockOSShiftKeychain(ctx context.Context, account string) (func(), error) {
	dir, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	return lockShiftRecord(ctx, filepath.Join(dir, ".goadmin-mcp", "shift-locks"), account)
}

func lockShiftRecord(ctx context.Context, dir, account string) (func(), error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	lock := flock.New(filepath.Join(dir, account+".lock"), flock.SetPermissions(0o600))
	locked, err := lock.TryLockContext(ctx, 25*time.Millisecond)
	if err != nil {
		return nil, err
	}
	if !locked {
		return nil, context.DeadlineExceeded
	}
	return func() { _ = lock.Close() }, nil
}

type shiftKeychainResult[T any] struct {
	value T
	err   error
}

func withShiftKeychain[T any](
	ctx context.Context, r *shiftRecord, writes bool, operation func() (T, error),
) (T, error) {
	var zero T
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	ctx, cancel := context.WithTimeout(ctx, r.store.timeout)
	defer cancel()
	result := make(chan shiftKeychainResult[T])
	// The provider API has no context and can leave a system prompt pending.
	// Detach the caller on timeout, but keep the OS lock until a late write or
	// delete finishes. This client makes no more provider calls after fallback.
	abandoned := make(chan struct{})
	var unlock func()
	if writes {
		unlock = r.unlock
	}
	go func() {
		value, err := operation()
		select {
		case result <- shiftKeychainResult[T]{value, err}:
		case <-abandoned:
			if unlock != nil {
				unlock()
			}
		}
	}()
	select {
	case out := <-result:
		return out.value, out.err
	case <-ctx.Done():
		if writes {
			r.unlock = nil
		}
		close(abandoned)
		return zero, ctx.Err()
	}
}

func (r *shiftRecord) read(ctx context.Context) string {
	s := r.store
	if s.memoryOnly.Load() {
		return ""
	}
	raw, err := withShiftKeychain(ctx, r, false, func() (string, error) {
		return s.keychain.get(shiftKeychainService, s.account)
	})
	if errors.Is(err, keyring.ErrNotFound) {
		return ""
	}
	if err != nil {
		if ctx.Err() == nil {
			s.fallback()
		}
		return ""
	}
	return raw
}

func (r *shiftRecord) load(ctx context.Context) savedShift {
	raw := r.read(ctx)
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

func (r *shiftRecord) discard(ctx context.Context, entry savedShift, secret string) {
	s := r.store
	if s.memoryOnly.Load() || entry.Pairing == nil || entry.Pairing.DeviceSecret != secret {
		return
	}
	_, err := withShiftKeychain(ctx, r, true, func() (struct{}, error) {
		return struct{}{}, s.keychain.remove(shiftKeychainService, s.account)
	})
	if err != nil && !errors.Is(err, keyring.ErrNotFound) && ctx.Err() == nil {
		s.fallback()
	}
}

func (r *shiftRecord) save(ctx context.Context, value savedShift) bool {
	s := r.store
	if s.memoryOnly.Load() {
		return false
	}
	raw, err := json.Marshal(value)
	if err != nil || len(raw) > shiftKeychainMaxSize {
		s.fallback()
		return false
	}
	_, err = withShiftKeychain(ctx, r, true, func() (struct{}, error) {
		return struct{}{}, s.keychain.set(shiftKeychainService, s.account, string(raw))
	})
	if err != nil || r.read(ctx) != string(raw) {
		if ctx.Err() == nil {
			s.fallback()
		}
		return false
	}
	return true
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
