// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"context"
	"image/color"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// report is one outcome the detail reported to the lineup.
type report struct {
	// err is the outcome.
	err error
	// key is the source's key.
	key string
	// gen is the generation of the call.
	gen uint64
}

// fakeLineup is a lineup with a generation the test can bump, whose active source is the first it
// lists, and which records the outcomes it is told about.
type fakeLineup struct {
	// Catalog panics on the calls the detail never makes.
	view.Catalog

	// ctx is the generation's context.
	ctx context.Context //nolint:containedctx // The fake hands out the generation's context.
	// reports records the outcomes, in order.
	reports []report
	// list holds the sources, the active one first, or none.
	list []source.Connection
	// gen is the current generation.
	gen uint64
}

// failedMsg delivers a player call that failed.
type failedMsg struct {
	// err is the failure.
	err error
}

// noMarks marks no row as a favorite.
type noMarks struct{}

// noCovers has loaded no cover.
type noCovers struct{}

// The fakes serve the detail.
var (
	_ view.Catalog = (*fakeLineup)(nil)
	_ view.Marks   = noMarks{}
	_ view.Covers  = noCovers{}
)

// Active returns the first source, which is the active one.
//
// Returns:
//   - source.Connection: the source.
//   - bool: false when there is none.
func (l *fakeLineup) Active() (source.Connection, bool) {
	if len(l.list) == 0 {
		return source.Connection{}, false
	}

	return l.list[0], true
}

// Generation returns the current generation.
//
// Returns:
//   - context.Context: the generation's context.
//   - uint64: its number.
func (l *fakeLineup) Generation() (context.Context, uint64) {
	return l.ctx, l.gen
}

// Report records an outcome.
//
// Parameters:
//   - gen: the generation it belongs to.
//   - key: the source's key.
//   - err: the failure, or nil.
func (l *fakeLineup) Report(gen uint64, key string, err error) {
	l.reports = append(l.reports, report{err: err, key: key, gen: gen})
}

// Album reports that no album is a favorite.
//
// Returns:
//   - bool: always false.
func (noMarks) Album(*catalog.Album) bool { return false }

// Artist reports that no artist is a favorite.
//
// Returns:
//   - bool: always false.
func (noMarks) Artist(*catalog.Artist) bool { return false }

// Track reports that no track is a favorite.
//
// Returns:
//   - bool: always false.
func (noMarks) Track(*catalog.Track) bool { return false }

// Queued reports that no queue entry is a favorite.
//
// Returns:
//   - bool: always false.
func (noMarks) Queued(*queue.Item) bool { return false }

// Cover returns no cover, which makes the placeholder show.
//
// Returns:
//   - *artwork.Tile: always nil.
func (noCovers) Cover(string, string, artwork.TileSize, color.Color) *artwork.Tile { return nil }

// testCall returns a caller that runs each player call at once under the test's context, and
// delivers its failure as a failedMsg.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - func(func(context.Context) error) tea.Cmd: the caller.
func testCall(t *testing.T) func(fn func(ctx context.Context) error) tea.Cmd {
	t.Helper()

	return func(fn func(ctx context.Context) error) tea.Cmd {
		return func() tea.Msg {
			if err := fn(t.Context()); err != nil {
				return failedMsg{err: err}
			}

			return nil
		}
	}
}

// lineupOf returns the fake lineup a test detail lists under.
//
// Parameters:
//   - d: the detail.
//
// Returns:
//   - *fakeLineup: the lineup.
func lineupOf(d *Detail) *fakeLineup {
	lineup, _ := d.rt.Lineup.(*fakeLineup)

	return lineup
}

// listFrom sets the active source's browser, which the album detail loads its tracks from.
//
// Parameters:
//   - d: the detail.
//   - browser: the browser.
func listFrom(d *Detail, browser source.Browser) {
	lineupOf(d).list[0].Browser = browser
}

// newDetail returns the detail of the board's album open over the local files in generation 1. It
// is as tall as the full layout's main panel and has no tracks loaded, and drives ctrl.
//
// Parameters:
//   - t: the test.
//   - ctrl: the player the detail drives.
//
// Returns:
//   - *Detail: the detail.
//   - *fakeLineup: the lineup it lists under.
func newDetail(t *testing.T, ctrl view.Player) (*Detail, *fakeLineup) {
	t.Helper()

	local := source.Connection{Key: source.LocalKey, Name: "Local"}
	local.Browser = &detailBrowser{err: nil, tracks: library.DetailTracks(), asked: nil}

	lineup := &fakeLineup{ctx: t.Context(), reports: nil, list: []source.Connection{local}, gen: 1}
	d := New(&view.Runtime{
		Ctx: t.Context(), Run: designtest.Run(t), Player: ctrl, Lineup: lineup, Favorites: nil,
		Call: testCall(t), Load: nil, State: nil, Gone: nil, Now: nil,
	})
	album := library.DetailAlbum()

	d.Resize(29)
	d.Open(&album, "")

	return d, lineup
}

// loadedDetail returns the album detail of the board's album with its tracks loaded in
// generation 1, the cursor on the first track, and room for the number of tracks passed in.
//
// Parameters:
//   - t: the test.
//   - ctrl: the player the detail drives.
//   - rows: how many tracks show at once.
//
// Returns:
//   - *Detail: the detail.
func loadedDetail(t *testing.T, ctrl view.Player, rows int) *Detail {
	t.Helper()

	d, _ := newDetail(t, ctrl)
	d.list.Gen = 0

	require.True(t, d.Update(d.Load()()))
	require.True(t, d.list.Loaded)

	d.list.Rows = rows

	return d
}

// favoriteRefs marks the albums and the tracks whose Refs it holds as favorites.
type favoriteRefs map[string]bool

// The fake serves the detail's marks.
var _ view.Marks = favoriteRefs{}

// Album reports whether the album's Ref is a favorite.
//
// Parameters:
//   - album: the album.
//
// Returns:
//   - bool: whether it is.
func (f favoriteRefs) Album(album *catalog.Album) bool { return f[album.Ref] }

// Artist reports that no artist is a favorite.
//
// Returns:
//   - bool: always false.
func (favoriteRefs) Artist(*catalog.Artist) bool { return false }

// Track reports whether the track's Ref is a favorite.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - bool: whether it is.
func (f favoriteRefs) Track(track *catalog.Track) bool { return f[track.Ref] }

// Queued reports that no queue entry is a favorite.
//
// Returns:
//   - bool: always false.
func (favoriteRefs) Queued(*queue.Item) bool { return false }
