// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package history

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// TestRecordList covers keeping plays and listing them newest first, a page at a time, with the
// count as the total, the snapshot each keeps, and an offset past the end.
func TestRecordList(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	plays := NewLog(newStore(t))

	for i, title := range []string{"Angel", "Teardrop", "Inertia Creeps"} {
		record(t, plays, entry(uint64(i+1), title, 6*time.Minute).Item, i)
	}

	all, err := plays.List(ctx, sources.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)
	assert.Equal(t, 3, all.Total)
	assert.Equal(t, []string{"Inertia Creeps", "Teardrop", "Angel"}, titles(all))

	newest := all.Items[0]
	assert.Equal(t, []any{"local", "/music/Inertia Creeps.flac", "Massive Attack", "Mezzanine", 6 * time.Minute},
		[]any{newest.Source, newest.Ref, newest.Artist, newest.Album, newest.Duration})
	assert.Equal(t, testStart.Add(2*time.Minute).Unix(), newest.Started.Unix())
	assert.Equal(t, 30*time.Second, newest.Heard)

	page, err := plays.List(ctx, sources.ListQuery{Offset: 1, Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, []string{"Teardrop"}, titles(page))

	past, err := plays.List(ctx, sources.ListQuery{Offset: 9, Limit: 1})
	require.NoError(t, err)
	assert.Empty(t, past.Items)
	assert.Equal(t, 3, past.Total)
}

// TestLastPlayed covers when a page of rows last played, in one query: the latest of several
// plays, a ref of raw bytes, a station by its ID, a row never played, and no rows at all.
func TestLastPlayed(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	plays := NewLog(newStore(t))

	angel := entry(1, "Angel", 0).Item
	raw := angel
	raw.Ref = "/music/\xff.flac"

	record(t, plays, angel, 0)
	record(t, plays, raw, 1)
	record(t, plays, angel, 5)
	record(t, plays, playback.Item{Source: "radio", Ref: "https://radio.example/live", Title: "Live"}, 6)

	keys := []Key{
		{Source: "local", Ref: angel.Ref},
		{Source: "local", Ref: raw.Ref},
		{Source: "local", Ref: "/music/x.flac"},
		{Source: "radio", Ref: ""},
	}

	found, err := plays.LastPlayed(ctx, keys)
	require.NoError(t, err)
	assert.Equal(t, map[Key]time.Time{
		keys[0]: time.Unix(testStart.Add(5*time.Minute).Unix(), 0),
		keys[1]: time.Unix(testStart.Add(time.Minute).Unix(), 0),
	}, found, "a station the user did not add has no ref to find it by")

	found, err = plays.LastPlayed(ctx, nil)
	require.NoError(t, err)
	assert.Empty(t, found)
}
