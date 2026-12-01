package host

import (
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	navigationReturnKey = "returnTo"
	maxNavigationHref   = 4096
)

// NavigationSource describes the page to which an operator can return. Path is
// the exact root-relative URL path. QueryKeys names the scalar query parameters
// that describe the view. An empty Fallback uses Path. The host application
// supplies its canonical routes and retains responsibility for authorization.
type NavigationSource struct {
	Path      string
	QueryKeys []string
	Fallback  string
}

// ReturnHref normalizes the source the operator carried to the current page.
// An absent or invalid source uses the configured fallback.
func (s NavigationSource) ReturnHref(raw string) string {
	href, ok := s.normalize(raw)
	if ok {
		return href
	}
	if s.Fallback != "" {
		return s.Fallback
	}
	return s.Path
}

// WithReturn carries a validated source to a host-built, root-relative target.
// The target may already have query parameters or a fragment, but its route
// and authorization are the caller's responsibility.
func (s NavigationSource) WithReturn(target, raw string) string {
	href, ok := s.normalize(raw)
	if !ok || href == s.ReturnHref("") {
		return target
	}

	path, fragment, hasFragment := strings.Cut(target, "#")
	separator := "?"
	if strings.Contains(path, "?") {
		separator = "&"
	}
	path += separator + navigationReturnKey + "=" + navigationEscape(href)
	if hasFragment {
		path += "#" + fragment
	}
	return path
}

func (s NavigationSource) normalize(raw string) (string, bool) {
	value, _, _ := strings.Cut(raw, "#")
	path, query, _ := strings.Cut(value, "?")
	if path != s.Path || !validNavigationPath(path) {
		return "", false
	}
	normalized, ok := s.normalizeQuery(query)
	if !ok {
		return "", false
	}
	if normalized != "" {
		path += "?" + normalized
	}
	return path, len(path) <= maxNavigationHref
}

func (s NavigationSource) normalizeQuery(query string) (string, bool) {
	if strings.ContainsRune(query, ';') {
		return "", false
	}
	parts := make([]string, 0, len(s.QueryKeys))
	seen := make(map[string]struct{}, len(s.QueryKeys))
	for part := range strings.SplitSeq(query, "&") {
		if part == "" {
			continue
		}
		encodedKey, encodedValue, _ := strings.Cut(part, "=")
		key, keyErr := url.QueryUnescape(encodedKey)
		value, valueErr := url.QueryUnescape(encodedValue)
		if keyErr != nil || valueErr != nil || !validNavigationText(key) || !validNavigationText(value) {
			return "", false
		}
		if slices.Contains(s.QueryKeys, key) {
			if _, duplicate := seen[key]; duplicate {
				return "", false
			}
			seen[key] = struct{}{}
			parts = append(parts, navigationEscape(key)+"="+navigationEscape(value))
		}
	}
	return strings.Join(parts, "&"), true
}

func validNavigationPath(path string) bool {
	if !strings.HasPrefix(path, "/") || strings.Contains(path, "//") {
		return false
	}
	for raw := range strings.SplitSeq(path, "/") {
		segment, err := url.PathUnescape(raw)
		if err != nil || !validNavigationText(segment) || segment == "." || segment == ".." ||
			strings.ContainsAny(segment, "/\\%") || strings.ContainsAny(raw, " \\?#") {
			return false
		}
	}
	return true
}

func validNavigationText(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsFunc(s, func(r rune) bool { return r < ' ' || r == '\x7f' })
}

var navigationFormEscapes = strings.NewReplacer("~", "%7E", "%2A", "*")

func navigationEscape(s string) string {
	// Match URLSearchParams' form encoding and preserve input parameter order.
	return navigationFormEscapes.Replace(url.QueryEscape(s))
}
