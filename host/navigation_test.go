package host_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/assurrussa/goadmin/host"
)

func TestNavigationReturnFixtures(t *testing.T) {
	data, err := os.ReadFile("../resources/testdata/navigation-return.json")
	require.NoError(t, err)
	var fixtures []struct {
		Name      string   `json:"name"`
		Path      string   `json:"path"`
		Raw       string   `json:"raw"`
		Fallback  string   `json:"fallback"`
		Want      string   `json:"want"`
		Repeat    string   `json:"repeat"`
		Count     int      `json:"count"`
		ExtraKeys []string `json:"extraKeys"`
	}
	require.NoError(t, json.Unmarshal(data, &fixtures))
	for _, f := range fixtures {
		t.Run(f.Name, func(t *testing.T) {
			source := host.NavigationSource{
				Path: f.Path, Fallback: f.Fallback, QueryKeys: append([]string{"page", "search"}, f.ExtraKeys...),
			}
			raw := f.Raw + strings.Repeat(f.Repeat, f.Count)
			want := f.Want
			if f.Want == f.Raw {
				want = raw
			}
			require.Equal(t, want, source.ReturnHref(raw))
		})
	}
}

func TestNavigationCarriesValidReturnIntoHostDestination(t *testing.T) {
	source := host.NavigationSource{Path: "/reports/42", QueryKeys: []string{"page"}}
	require.Equal(t, "/detail?view=summary&returnTo=%2Freports%2F42%3Fpage%3D2#heading",
		source.WithReturn("/detail?view=summary#heading", "/reports/42?page=2"))
	require.Equal(t, "/detail", source.WithReturn("/detail", "/other?page=2"))
}
