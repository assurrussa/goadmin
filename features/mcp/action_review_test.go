package mcp //nolint:testpackage // Verify private review validation shared by storage and browser rendering.

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReviewChangeLimitsMatchReadingPath(t *testing.T) {
	legacyLarge := ActionSnapshot{Fields: []ReviewField{{Label: "Legacy text", Value: strings.Repeat("a", 300<<10)}}}
	require.NoError(t, validateReview(legacyLarge, false))
	require.Error(t, validateReview(legacyLarge, true))

	change := ReviewChange{Label: "Description", Before: strings.Repeat("b", 256<<10), After: strings.Repeat("c", 256<<10)}
	snapshot := ActionSnapshot{Changes: []ReviewChange{change}}
	require.NoError(t, validateReview(snapshot, true))

	snapshot.Changes = append(snapshot.Changes, change)
	require.Error(t, validateReview(snapshot, true), "both values and labels count against the stored snapshot")
	require.NoError(t, validateReview(snapshot, false))
	snapshot.Changes[0].Before += "\x00"
	require.Error(t, validateReview(snapshot, false), "browser-only reviews still require valid plain text")
}
