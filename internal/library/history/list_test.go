// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package history

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TestRecordList covers keeping plays and listing them newest first, a page at a time:
//   - the count as the total.
//   - the snapshot each keeps.
//   - an offset past the end.
func TestRecordList(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	plays := NewLog(newStore(t))

	for i, title := range []string{"Angel", "Teardrop", "Inertia Creeps"} {
		record(t, plays, entry(uint64(i+1), title, 6*time.Minute).Item, i)
	}

	all, err := plays.List(ctx, catalog.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)
	assert.Equal(t, 3, all.Total)
	assert.Equal(t, []string{"Inertia Creeps", "Teardrop", "Angel"}, titles(all))

	newest := all.Items[0]
	assert.Equal(t, []any{
		"local", "/music/Inertia Creeps.flac", "Massive Attack", "Massive Attack", "Mezzanine", 6 * time.Minute,
	}, []any{newest.Source, newest.Ref, newest.Artist, newest.ArtistRef, newest.Album, newest.Duration})
	assert.Equal(t, testStart.Add(2*time.Minute).Unix(), newest.Started.Unix())
	assert.Equal(t, 30*time.Second, newest.Heard)

	page, err := plays.List(ctx, catalog.ListQuery{Offset: 1, Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, []string{"Teardrop"}, titles(page))

	past, err := plays.List(ctx, catalog.ListQuery{Offset: 9, Limit: 1})
	require.NoError(t, err)
	assert.Empty(t, past.Items)
	assert.Equal(t, 3, past.Total)
}
