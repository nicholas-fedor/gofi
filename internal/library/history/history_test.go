// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package history

import (
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// testStart is when the tests' first play starts.
var testStart = time.Date(2026, time.October, 13, 9, 0, 0, 0, time.UTC)

// record keeps a play of an item that started some minutes after 09:00 UTC on October 13, 2026. The
// tests' first play starts then. It was streamed at revision 0 of its source. record fails the test on error.
//
// Parameters:
//   - t: the test.
//   - plays: the log.
//   - item: the item.
//   - n: the minutes after the first play starts.
func record(t *testing.T, plays *Log, item queue.Item, n int) {
	t.Helper()

	require.NoError(t, plays.Record(t.Context(), &Heard{
		Started: testStart.Add(time.Duration(n) * time.Minute), StreamTitle: "", Item: item, Heard: 30 * time.Second,
	}))
}

// titles returns the titles of a page of plays, in order.
//
// Parameters:
//   - page: the page.
//
// Returns:
//   - []string: the titles.
func titles(page catalog.Page[Play]) []string {
	found := make([]string, 0, len(page.Items))
	for i := range page.Items {
		found = append(found, page.Items[i].Title)
	}

	return found
}

// TestRecordPrunes covers the retention. Once more plays arrive than the log keeps, the oldest go
// and the newest stay.
func TestRecordPrunes(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	plays := NewLog(newStore(t))
	plays.keep = 3

	for i := range 5 {
		record(t, plays, entry(uint64(i+1), "Track "+strconv.Itoa(i+1), 0).Item, i)
	}

	all, err := plays.List(ctx, catalog.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)
	assert.Equal(t, 3, all.Total)
	assert.Equal(t, []string{"Track 5", "Track 4", "Track 3"}, titles(all))
	assert.Equal(t, keepPlays, NewLog(plays.db).keep, "gofi keeps 10000 plays")
}

// TestRecordStation covers a station's play.
//
// The station the user added keeps its ID and the name the user gave it, with the stream title it
// counted with. A station the user did not add keeps no ref. The address is never kept, even for a
// track whose ref is one.
func TestRecordStation(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := newStore(t)
	plays := NewLog(db)

	salad, err := stations.NewLibrary(db).AddStation(ctx, "Groove Salad", "https://ice.somafm.com/groovesalad", stations.Details{})
	require.NoError(t, err)

	require.NoError(t, plays.Record(ctx, &Heard{
		Started: testStart, StreamTitle: "Air - Alone in Kyoto", Heard: 30 * time.Second,
		Item: queue.Item{Source: "radio", Ref: "https://ice.somafm.com/groovesalad", Title: "SomaFM: Groove Salad"},
	}))
	record(t, plays, queue.Item{Source: "radio", Ref: "https://radio.example/live?token=secret", Title: "Live"}, 1)
	record(t, plays, queue.Item{
		Source: "youtube:2", Ref: "https://youtu.be/x?si=secret", Title: "Video", AlbumRef: "https://a.example/1",
	}, 2)

	all, err := plays.List(ctx, catalog.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)
	require.Len(t, all.Items, 3)

	assert.Equal(t, []any{"youtube:2", "", "Video", ""},
		[]any{all.Items[0].Source, all.Items[0].Ref, all.Items[0].Title, all.Items[0].AlbumRef})
	assert.Equal(t, []any{"radio", "", "Live"}, []any{all.Items[1].Source, all.Items[1].Ref, all.Items[1].Title})
	assert.Equal(t, []any{"radio", strconv.FormatInt(salad.ID, 10), "Groove Salad", "Air - Alone in Kyoto"},
		[]any{all.Items[2].Source, all.Items[2].Ref, all.Items[2].Title, all.Items[2].StreamTitle})
}

// TestClear covers deleting every play, which reports how many there were, and a clear of an empty
// history.
func TestClear(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	plays := NewLog(newStore(t))

	record(t, plays, entry(1, "Angel", 0).Item, 0)
	record(t, plays, entry(2, "Teardrop", 0).Item, 1)

	cleared, err := plays.Clear(ctx)
	require.NoError(t, err)
	assert.Equal(t, 2, cleared)

	cleared, err = plays.Clear(ctx)
	require.NoError(t, err)
	assert.Zero(t, cleared)
}

// TestLogFails covers a log whose database is closed, whose every operation fails.
func TestLogFails(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := newStore(t)
	plays := NewLog(db)
	require.NoError(t, db.Close())

	require.Error(t, plays.Record(ctx, &Heard{Started: testStart, Item: entry(1, "Angel", 0).Item}))
	require.Error(t, plays.Record(ctx, &Heard{Started: testStart, Item: queue.Item{Source: "radio", Ref: "x"}}))

	_, err := plays.Clear(ctx)
	require.Error(t, err)

	_, err = plays.List(ctx, catalog.ListQuery{Offset: 0, Limit: 0})
	require.Error(t, err)

	_, err = plays.PlayCount(ctx, Key{Source: "local", Ref: "/music/Angel.flac"})
	require.Error(t, err)
}

// TestOnChange covers telling of the changes to the plays. A recorded play and a clear each tell of
// themselves once. A clear of no plays and a failed change tell nothing.
func TestOnChange(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := newStore(t)
	told := 0
	plays := NewLog(db)
	plays.OnChange(func() { told++ })

	require.NoError(t, plays.Record(ctx, &Heard{
		Started: time.Now(), StreamTitle: "", Item: entry(1, "Angel", 0).Item, Heard: 30 * time.Second,
	}))

	cleared, err := plays.Clear(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, cleared)
	assert.Equal(t, 2, told)

	cleared, err = plays.Clear(ctx)
	require.NoError(t, err)
	assert.Zero(t, cleared)
	assert.Equal(t, 2, told, "clearing no plays changes nothing")

	require.NoError(t, db.Close())

	_, err = plays.Clear(ctx)
	require.Error(t, err)
	assert.Equal(t, 2, told, "a refused change tells nothing")
}
