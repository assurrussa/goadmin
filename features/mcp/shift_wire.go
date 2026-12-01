package mcp

import (
	"net"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

const (
	shiftVersion     = 1
	shiftConsentPath = "/agent-connections/shift"
	shiftDevicePath  = shiftConsentPath + "/device"
	shiftLifetime    = 8 * time.Hour
)

type shiftPairInput struct {
	Paths     []string `json:"paths"`
	PublicKey string   `json:"public_key"` //nolint:tagliatelle // Agent device wire format.
	// An older peer can send this claim. Only /remember confirms persistence.
	RememberClient bool `json:"remember_client"` //nolint:tagliatelle // Existing device wire format.
}

type shiftExchangeInput struct {
	DeviceSecret string `json:"device_secret"` //nolint:tagliatelle // Existing device wire format.
}

type shiftExchangeOutput struct {
	ShiftID   string    `json:"shift_id"`   //nolint:tagliatelle // Agent device wire format.
	ExpiresAt time.Time `json:"expires_at"` //nolint:tagliatelle // Agent device wire format.
	Paths     []string  `json:"paths"`
}

type shiftChallengeInput struct {
	ShiftID string `json:"shift_id"` //nolint:tagliatelle // Agent device wire format.
	Path    string `json:"path"`
}

type shiftChallengeOutput struct {
	Challenge string `json:"challenge"`
}

type shiftRenewInput struct {
	ShiftID   string `json:"shift_id"` //nolint:tagliatelle // Agent device wire format.
	Path      string `json:"path"`
	Challenge string `json:"challenge"`
	Signature string `json:"signature"`
}

type shiftRenewOutput struct {
	Token     string `json:"access_token"` //nolint:tagliatelle // Existing device wire format.
	ExpiresIn int    `json:"expires_in"`   //nolint:tagliatelle // Existing device wire format.
}

// The canonical origin, literal resource path and URL-safe identifiers do not
// contain line breaks. Bind each proof to the exact operation and server.
func shiftProof(origin, shiftID, path, challenge string) []byte {
	if parsed, err := url.Parse(origin); err == nil {
		origin = canonicalShiftOrigin(parsed)
	}
	return []byte(strings.Join([]string{"goadmin-mcp-shift-renew-v1", origin, shiftID, path, challenge}, "\n"))
}

func canonicalShiftOrigin(origin *url.URL) string {
	host, port := origin.Hostname(), origin.Port()
	if (origin.Scheme == schemeHTTPS && port == "443") || (origin.Scheme == schemeHTTP && port == "80") {
		port = ""
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		host = ip.String()
	} else {
		host = strings.ToLower(host)
	}
	if port != "" {
		host = net.JoinHostPort(host, port)
	} else if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	return (&url.URL{Scheme: origin.Scheme, Host: host}).String()
}
