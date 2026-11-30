package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestStrictConfig(t *testing.T) {
	const valid = `{"version":1,"admin_url":"https://admin.test","resource_paths":["/agent/a","/agent/b"]}`
	cfg, err := decodeConfig(strings.NewReader(valid))
	require.NoError(t, err)
	require.Equal(t, []string{"/agent/a", "/agent/b"}, cfg.ResourcePaths)
	for _, invalid := range []string{
		valid + "{}", valid + "!", valid[:len(valid)-1], "[]", "null", "",
		strings.Replace(valid, "1", "2", 1),
		strings.Replace(valid, `"version":1`, `"version":2,"version":1`, 1),
		strings.Replace(valid, `"admin_url"`, `"ADMIN_URL"`, 1),
		strings.Replace(valid, `"resource_paths"`, `"token":"SECRET","resource_paths"`, 1),
		strings.Replace(valid, `["/agent/a","/agent/b"]`, `[]`, 1),
		strings.Replace(valid, `"version":1,`, "", 1),
	} {
		_, err := decodeConfig(strings.NewReader(invalid))
		require.Error(t, err, invalid)
		require.NotContains(t, err.Error(), "SECRET")
	}
}

func TestLegacyFlagsAndFileAreExclusive(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, os.WriteFile(file, []byte(`{"version":1,"admin_url":"https://file.test","resource_paths":["/file"]}`), 0o600))
	getenv := func(key string) string {
		if key == "GOADMIN_URL" {
			return "https://env.test"
		}
		return "/env"
	}
	cfg, err := parseConfig([]string{"-admin-url", "https://flag.test"}, getenv, io.Discard)
	require.NoError(t, err)
	require.Equal(t, "https://flag.test", cfg.Origin)
	require.Equal(t, []string{"/env"}, cfg.ResourcePaths)
	require.False(t, cfg.fromFile)
	unexpectedEnv := func(string) string { t.Fatal("read legacy env with -config"); return "" }
	cfg, err = parseConfig([]string{"-config", file}, unexpectedEnv, io.Discard)
	require.NoError(t, err)
	require.Equal(t, "https://file.test", cfg.Origin)
	require.Equal(t, []string{"/file"}, cfg.ResourcePaths)
	require.True(t, cfg.fromFile)
	for _, flag := range []string{"-resource-path=", "-admin-url=https://flag.test"} {
		_, err = parseConfig([]string{flag, "-config", file}, getenv, io.Discard)
		require.Error(t, err)
	}
}
