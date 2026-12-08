// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// gone answers that the items titled in titles cannot play, as their source is gone.
type gone struct {
	// titles are the titles of the items whose source is gone.
	titles map[string]bool
	// err fails the check when set.
	err error
	// short answers for one item fewer than asked, as a broken check might.
	short bool
}

// errCheck is what a failing check fails with.
var errCheck = errors.New("check failed")

// Check marks the items titled in titles as [availability.SourceGone].
//
// Parameters:
//   - _: the context.
//   - items: the items.
//
// Returns:
//   - []availability.Availability: one per item, or one fewer when short.
//   - error: g.err.
func (g gone) Check(_ context.Context, items []queue.Item) ([]availability.Availability, error) {
	if g.err != nil {
		return nil, g.err
	}

	found := make([]availability.Availability, 0, len(items))
	for i := range items {
		if g.titles[items[i].Title] {
			found = append(found, availability.SourceGone)
		} else {
			found = append(found, availability.Available)
		}
	}

	if g.short {
		found = found[:len(found)-1]
	}

	return found, nil
}

// TestItemsRoundTrip covers an item coming back from a playlist exactly as it went in, naming the
// playlist as where it is queued from. It keeps every metadata field, the gains known and unknown,
// and a local ref that is not valid UTF-8, which the column keeps as bytes.
func TestItemsRoundTrip(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := withPlaylist(t)

	file := song("File")
	file.Source, file.Ref = "local", "/music/caf\xe9.flac"
	file.Gain = audio.Gain{}

	want := []queue.Item{song("Full"), file}

	_, err := lib.Add(ctx, "Mix", want)
	require.NoError(t, err)

	playlist, err := lib.Find(ctx, "Mix")
	require.NoError(t, err)

	for i := range want {
		want[i].From = catalog.Origin{Source: source.PlaylistsKey, Ref: strconv.FormatInt(playlist.ID, 10)}
	}

	items, skipped, err := lib.Items(ctx, playlist.ID)
	require.NoError(t, err)
	assert.Zero(t, skipped)
	assert.Equal(t, want, items)
	assert.Equal(t, want[0].From, Origin(playlist.ID))

	page, err := lib.Entries(ctx, playlist.ID, catalog.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)
	require.Len(t, page.Items, 2)
	assert.Equal(t, testNow.Unix(), page.Items[0].Added.Unix())
	assert.Equal(t, 1, page.Items[1].Position)
}

// TestEntriesPages covers paging the entries:
//   - a page has at most its limit of entries from its offset.
//   - the total is the playlist's count.
//   - an offset past the end returns an empty page.
//   - a playlist nothing has is refused.
func TestEntriesPages(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := withPlaylist(t, "A", "B", "C", "D", "E")

	playlist, err := lib.Find(ctx, "Mix")
	require.NoError(t, err)

	page, err := lib.Entries(ctx, playlist.ID, catalog.ListQuery{Offset: 1, Limit: 2})
	require.NoError(t, err)
	assert.Equal(t, 5, page.Total)
	require.Len(t, page.Items, 2)
	assert.Equal(t, "B", page.Items[0].Item.Title)
	assert.Equal(t, 1, page.Items[0].Position)
	assert.Equal(t, "C", page.Items[1].Item.Title)

	page, err = lib.Entries(ctx, playlist.ID, catalog.ListQuery{Offset: 4, Limit: 2})
	require.NoError(t, err)
	assert.Len(t, page.Items, 1, "a page shorter than its limit ends the listing")

	page, err = lib.Entries(ctx, playlist.ID, catalog.ListQuery{Offset: 9, Limit: 2})
	require.NoError(t, err)
	assert.Empty(t, page.Items)

	_, err = lib.Entries(ctx, playlist.ID+1, catalog.ListQuery{Offset: 0, Limit: 2})
	require.ErrorIs(t, err, ErrNoPlaylist)
}

// TestItemsSkipUnavailable covers playing a playlist with entries that cannot play: the entries
// list each with its availability, and the items leave them out and count them.
func TestItemsSkipUnavailable(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := withPlaylist(t, "A", "B", "C")
	lib.checker = gone{titles: map[string]bool{"B": true}, err: nil, short: false}

	playlist, err := lib.Find(ctx, "Mix")
	require.NoError(t, err)

	page, err := lib.Entries(ctx, playlist.ID, catalog.ListQuery{Offset: 0, Limit: 10})
	require.NoError(t, err)
	require.Len(t, page.Items, 3)
	assert.Equal(t, []availability.Availability{availability.Available, availability.SourceGone, availability.Available},
		[]availability.Availability{page.Items[0].Availability, page.Items[1].Availability, page.Items[2].Availability})

	items, skipped, err := lib.Items(ctx, playlist.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, skipped)
	require.Len(t, items, 2)
	assert.Equal(t, "C", items[1].Title)
}

// TestEntriesCheckFails covers a check that fails, which fails the listing. It also covers one that
// answers for fewer items than asked, whose missing answers read as gone.
func TestEntriesCheckFails(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := withPlaylist(t, "A", "B")

	playlist, err := lib.Find(ctx, "Mix")
	require.NoError(t, err)

	lib.checker = gone{titles: nil, err: errCheck, short: false}

	_, _, err = lib.Items(ctx, playlist.ID)
	require.ErrorIs(t, err, errCheck)

	lib.checker = gone{titles: nil, err: nil, short: true}

	page, err := lib.Entries(ctx, playlist.ID, catalog.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)
	assert.Equal(t, availability.SourceGone, page.Items[1].Availability)
}
