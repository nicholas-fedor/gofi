// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package view

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// fakeCatalog is a lineup of sources with the first active.
type fakeCatalog struct {
	// list holds the sources.
	list []source.Connection
}

// recordingPlayer records the items handed to its Add and PlayNext, and refuses with err. Its other
// methods are the nil player's, which the tests never call.
type recordingPlayer struct {
	Player

	// err is what Add and PlayNext return.
	err error
	// added holds the items of each Add.
	added [][]queue.Item
	// next holds the items of each PlayNext.
	next [][]queue.Item
}

// The fake serves the active sources.
var _ Catalog = fakeCatalog{list: nil}

// errRefused is the failure the tests' player refuses with.
var errRefused = errors.New("the player refused")

// Active returns the first source.
//
// Returns:
//   - source.Connection: the source.
//   - bool: false when there is none.
func (c fakeCatalog) Active() (source.Connection, bool) {
	if len(c.list) == 0 {
		return source.Connection{}, false
	}

	return c.list[0], true
}

// Choices returns every source.
//
// Returns:
//   - []sourcelist.Choice: the sources.
func (c fakeCatalog) Choices() []sourcelist.Choice {
	choices := make([]sourcelist.Choice, 0, len(c.list))
	for i := range c.list {
		choices = append(choices, sourcelist.Choice{
			Key: c.list[i].Key, Name: c.list[i].Name, Host: "", Count: 0, Status: c.list[i].Status, Counted: false,
		})
	}

	return choices
}

// Bump does nothing, since the active sources start no generation.
func (fakeCatalog) Bump() {}

// Generation returns the first generation.
//
// Returns:
//   - context.Context: an empty context.
//   - uint64: always 1.
func (fakeCatalog) Generation() (context.Context, uint64) {
	return context.TODO(), 1
}

// Report drops the outcome.
func (fakeCatalog) Report(uint64, string, error) {}

// Tallied drops the count.
func (fakeCatalog) Tallied(string, int) {}

// Add records items.
//
// Parameters:
//   - items: the items.
//
// Returns:
//   - error: the player's err.
func (p *recordingPlayer) Add(_ context.Context, items []queue.Item) error {
	p.added = append(p.added, items)

	return p.err
}

// PlayNext records items.
//
// Parameters:
//   - items: the items.
//
// Returns:
//   - error: the player's err.
func (p *recordingPlayer) PlayNext(_ context.Context, items []queue.Item) error {
	p.next = append(p.next, items)

	return p.err
}

// TestKeys covers the keys of albums and tracks, each appended after the keys so far.
func TestKeys(t *testing.T) {
	t.Parallel()

	album := catalog.Album{Source: source.LocalKey, Ref: "Air\x1fMoon Safari", Title: "Moon Safari"}
	track := catalog.Track{Source: source.LocalKey, Ref: "angel.flac", Title: "Angel"}
	first := favorites.StreamKey("https://groove.example/stream")

	keys := AlbumKeys([]favorites.Key{first}, slices.Values([]catalog.Album{album}))
	keys = TrackKeys(keys, slices.Values([]catalog.Track{track}))

	assert.Equal(t, []favorites.Key{
		first, favorites.AlbumKey(&album), favorites.TrackKey(source.LocalKey, "angel.flac"),
	}, keys)
}

// TestActiveSources covers the source side of a tab that lists the active source, whose choices are
// the lineup's. The listed source is the active one, and a pick or a step requests another active
// source from the TUI.
func TestActiveSources(t *testing.T) {
	t.Parallel()

	side := ActiveSources{Lineup: fakeCatalog{list: []source.Connection{{Key: source.LocalKey, Name: "Local"}}}}

	assert.Equal(t, source.LocalKey, side.Listed())
	assert.Equal(t, []menu.SourceEntry{{
		Key: source.LocalKey, Name: "Local", Mark: "●", MarkTone: theme.TextDim, Label: "", LabelTone: theme.TextDim,
	}}, side.Choices(), "a source not checked yet shows the dim dot")
	assert.Equal(t, ActivateSourceMsg{Key: "server:1", Step: 0}, side.Choose("server:1")())
	assert.Equal(t, ActivateSourceMsg{Key: "", Step: -1}, side.Step(-1)())
	assert.Empty(t, ActiveSources{Lineup: fakeCatalog{list: nil}}.Listed(), "no source")
}

// TestEnqueue covers the two ways items join the queue. AddToQueue appends them through the
// player's Add, and PlayNext has them play next through its PlayNext, each wrapping the player's
// refusal.
func TestEnqueue(t *testing.T) {
	t.Parallel()

	items := []queue.Item{queue.ItemOf(catalog.Track{Source: source.LocalKey, Ref: "/music/a.flac", Title: "A"})}
	player := &recordingPlayer{Player: nil, added: nil, next: nil, err: nil}

	require.NoError(t, AddToQueue(t.Context(), player, items))
	require.NoError(t, PlayNext(t.Context(), player, items))
	assert.Equal(t, [][]queue.Item{items}, player.added)
	assert.Equal(t, [][]queue.Item{items}, player.next)

	player.err = errRefused
	require.ErrorIs(t, AddToQueue(t.Context(), player, items), errRefused)
	require.ErrorIs(t, PlayNext(t.Context(), player, items), errRefused)
}
