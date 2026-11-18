// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package view

import (
	"context"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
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

// The fake serves the active sources.
var _ Catalog = fakeCatalog{list: nil}

// Active returns the first source.
func (c fakeCatalog) Active() (source.Connection, bool) {
	if len(c.list) == 0 {
		return source.Connection{}, false
	}

	return c.list[0], true
}

// Choices returns every source.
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
func (fakeCatalog) Generation() (context.Context, uint64) {
	return context.TODO(), 1
}

// Report drops the outcome.
func (fakeCatalog) Report(uint64, string, error) {}

// Tallied drops the count.
func (fakeCatalog) Tallied(string, int) {}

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

// TestActiveSources covers the source side of a tab that lists the active source. Its choices are
// the lineup's, as the source menu draws them. The listed source is the active one, and a pick or
// a step asks the TUI for another active source.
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
