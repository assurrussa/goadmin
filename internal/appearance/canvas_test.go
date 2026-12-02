package appearance //nolint:testpackage // Exercises the request transition before persistence.

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

const jsonNull = `null`

func TestCanvasAndLinkRequestTransitions(t *testing.T) {
	old := Snapshot{LinkColor: ThemePair[string]{Light: "#123456", Dark: "#FEDCBA"}}
	colors := json.RawMessage(`{"light":"","dark":"#aAbBcC"}`)
	canvas := json.RawMessage(`{
"light":{"mode":"gradient","color":"#cfccca","colorEnd":"#00aaaa"},
"dark":{"mode":"inherit","color":"","colorEnd":""}}`)
	next, err := (SaveBrandingRequest{LinkColor: colors, CanvasBackground: canvas}).apply(old)
	require.NoError(t, err)
	require.Equal(t, ThemePair[string]{Dark: "#AABBCC"}, next.Public().LinkColor)
	require.Equal(t, Canvas{Mode: "gradient", Color: "#CFCCCA", ColorEnd: "#00AAAA"}, next.Document().Payload.CanvasBackground.Light)
	legacy, err := (SaveBrandingRequest{Name: "Old client"}).apply(next)
	require.NoError(t, err)
	require.Equal(t, next.LinkColor, legacy.LinkColor)
	require.Equal(t, next.CanvasBackground, legacy.CanvasBackground)
	reset, err := (SaveBrandingRequest{Reset: true}).apply(next)
	require.NoError(t, err)
	require.Equal(t, "inherit", reset.Public().CanvasBackground.Light.Mode)
	require.Empty(t, reset.Public().LinkColor.Dark)
	for _, raw := range []string{
		jsonNull, `{}`, `{"dark":""}`, `{"light":"","dark":null}`,
		`{"light":"url(x)","dark":""}`, `{"light":"","dark":"","other":""}`,
	} {
		_, err = (SaveBrandingRequest{LinkColor: json.RawMessage(raw)}).apply(next)
		require.ErrorIs(t, err, ErrInvalid, raw)
	}
	for _, raw := range []string{
		jsonNull, `{"mode":"inherit","color":"#123456","colorEnd":""}`,
		`{"mode":"solid","color":"#123456"}`, `{"mode":"gradient","color":"#123456","colorEnd":""}`,
		`{"mode":"image","color":"","colorEnd":""}`,
	} {
		_, err = (SaveBrandingRequest{CanvasBackground: json.RawMessage(`{"light":` + raw + `,
"dark":{"mode":"inherit","color":"","colorEnd":""}}`)}).apply(next)
		require.ErrorIs(t, err, ErrInvalid, raw)
	}
}

func TestPaletteRequestTransitions(t *testing.T) {
	old := Snapshot{Version: 9, PaletteID: "graphite", AccentColor: "#112233"}
	tests := []struct {
		name   string
		packet string
		want   string
	}{
		{"omitted", `{"version":9,"name":"legacy"}`, "graphite"},
		{"explicit inherit", `{"version":9,"paletteId":""}`, ""},
		{"ocean", `{"version":9,"paletteId":"ocean"}`, "ocean"},
		{"emerald", `{"version":9,"paletteId":"emerald"}`, "emerald"},
		{"violet", `{"version":9,"paletteId":"violet"}`, "violet"},
		{"mono", `{"version":9,"paletteId":"mono"}`, "mono"},
		{"reset", `{"version":9,"reset":true}`, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var request SaveBrandingRequest
			require.NoError(t, json.Unmarshal([]byte(tc.packet), &request))
			next, err := request.apply(old)
			require.NoError(t, err)
			require.Equal(t, tc.want, next.PaletteID)
			require.Equal(t, tc.want, next.Public().PaletteID)
			require.Equal(t, tc.want, next.Document().Payload.PaletteID)
			require.EqualValues(t, 10, next.Version)
		})
	}
	for _, raw := range []string{jsonNull, `false`, `0`, `[]`, `{}`, `"Graphite"`, `"other"`} {
		_, err := (SaveBrandingRequest{PaletteID: json.RawMessage(raw)}).apply(old)
		require.ErrorIs(t, err, ErrInvalid, raw)
	}
}
