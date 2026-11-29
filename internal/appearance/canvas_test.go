package appearance //nolint:testpackage // Exercises the request transition before persistence.

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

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
		`null`, `{}`, `{"dark":""}`, `{"light":"","dark":null}`,
		`{"light":"url(x)","dark":""}`, `{"light":"","dark":"","other":""}`,
	} {
		_, err = (SaveBrandingRequest{LinkColor: json.RawMessage(raw)}).apply(next)
		require.ErrorIs(t, err, ErrInvalid, raw)
	}
	for _, raw := range []string{
		`null`, `{"mode":"inherit","color":"#123456","colorEnd":""}`,
		`{"mode":"solid","color":"#123456"}`, `{"mode":"gradient","color":"#123456","colorEnd":""}`,
		`{"mode":"image","color":"","colorEnd":""}`,
	} {
		_, err = (SaveBrandingRequest{CanvasBackground: json.RawMessage(`{"light":` + raw + `,
"dark":{"mode":"inherit","color":"","colorEnd":""}}`)}).apply(next)
		require.ErrorIs(t, err, ErrInvalid, raw)
	}
}
