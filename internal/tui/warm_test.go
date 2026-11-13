// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stretchr/testify/mock"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/warm"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/mocks"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// warmLister is a YouTube source's browser that also warms its videos, recording each warm. It
// reports the videos a test marks unavailable.
type warmLister struct {
	*fakePlaylists

	// gone holds the refs of the videos marked unavailable.
	gone map[string]bool
	// warmed records the refs warmed, in order.
	warmed []string
	// canceled records the refs whose warm ended with its context.
	canceled []string
	// mu guards every field, since the warms run outside the update loop.
	mu sync.Mutex
	// hold makes each warm last until its context ends.
	hold bool
}

// The fake warms as the YouTube source does.
var _ source.Warmer = (*warmLister)(nil)

// Warm records the warm, and while held, waits for its context to end.
//
// Parameters:
//   - ctx: ends a held warm.
//   - ref: the video.
//
// Returns:
//   - error: the end of a held warm, or nil.
func (w *warmLister) Warm(ctx context.Context, ref string) error {
	w.mu.Lock()
	w.warmed = append(w.warmed, ref)
	hold := w.hold
	w.mu.Unlock()

	if !hold {
		return nil
	}

	<-ctx.Done()

	w.mu.Lock()
	defer w.mu.Unlock()

	w.canceled = append(w.canceled, ref)

	return ctx.Err()
}

// Unavailable reports whether the test marked the video.
//
// Parameters:
//   - ref: the video.
//
// Returns:
//   - bool: whether it is marked.
func (w *warmLister) Unavailable(ref string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.gone[ref]
}

// seen returns the refs warmed and canceled so far.
//
// Returns:
//   - []string: the warmed refs.
//   - []string: the canceled ones.
func (w *warmLister) seen() ([]string, []string) {
	w.mu.Lock()
	defer w.mu.Unlock()

	return slices.Clone(w.warmed), slices.Clone(w.canceled)
}

// reset forgets the warms so far.
func (w *warmLister) reset() {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.warmed, w.canceled = nil, nil
}

// warmModel builds the playlists model over a YouTube source that warms. The Playlists view is open
// on the detail of its first playlist.
//
// Parameters:
//   - t: the test.
//   - gone: the refs of the videos marked unavailable.
//
// Returns:
//   - *Model: the model.
//   - *warmLister: the source's browser.
//   - *mocks.MockControls: the controller mock, for setting expectations.
func warmModel(t *testing.T, gone ...string) (*Model, *warmLister, *mocks.MockControls) {
	t.Helper()

	lister := &warmLister{fakePlaylists: newFakePlaylists(), gone: map[string]bool{}}
	for _, ref := range gone {
		lister.gone[ref] = true
	}

	src := youtubeLister(lister.fakePlaylists)
	src.Browser, src.Lists = lister, lister
	src = withCapabilities(src)

	m, ctrl := playlistsModelWith(t, nil, src)

	pressAndLoad(t, m, tabPress(panelview.TabPlaylists))
	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	require.True(t, m.view.lists.Detailed())

	return m, lister, ctrl
}

// TestWarmPlaylist covers the first entry of a YouTube playlist's detail warming as the detail
// opens.
func TestWarmPlaylist(t *testing.T) {
	t.Parallel()

	_, lister, _ := warmModel(t)

	warmed, _ := lister.seen()
	assert.Contains(t, warmed, lister.videos[0].Ref, "the first entry warms as the detail opens")
}

// TestCursorItem covers the item the warms follow: the row under the cursor of the Playlists
// view's detail and the entry under the Queue view's cursor, and none while the Settings view or
// a dialog shows.
func TestCursorItem(t *testing.T) {
	t.Parallel()

	m, lister, _ := warmModel(t)

	send(m, keyRune('j'))
	assert.Equal(t, warm.Target{Source: boardYouTubeKey, Ref: lister.videos[1].Ref}, m.cursorItem())

	m.state = designtest.State()
	m.view.tab = panelview.TabQueue
	assert.Equal(t, warm.Target{Source: m.state.Queue[0].Item.Source, Ref: m.state.Queue[0].Item.Ref}, m.cursorItem())

	m.view.welcome = welcomeBoard(t)
	assert.Equal(t, warm.Target{}, m.cursorItem(), "the first run shows no row")
}

// TestUnavailableRows covers a YouTube playlist's videos its source found unavailable. Their rows
// dim with unavailable in place of the channel. Playing the playlist leaves them
// out, starting from the next video that can play, so nothing asks for them.
func TestUnavailableRows(t *testing.T) {
	t.Parallel()

	videos := playlists.LikedTracks()[:20]
	m, lister, ctrl := warmModel(t, videos[1].Ref, videos[2].Ref)
	playlist, _ := m.view.lists.Opened()

	frame := render(m.width, m.height, &m.state, &m.view, &m.palette)
	rows := strings.Split(frame.Plain(), "\n")
	at := slices.IndexFunc(rows, func(row string) bool { return strings.Contains(row, "  2  Glory Box") })
	require.GreaterOrEqual(t, at, 0)
	assert.Contains(t, rows[at], table.Unavailable)

	col := len([]rune(rows[at][:strings.Index(rows[at], "Glory Box")]))
	assert.Equal(t, m.palette.Dim.FG, frame.StyleAt(col, at).FG, "the row dims")

	lister.reset()
	send(m, keyRune('j'))

	kept := slices.Concat(videos[:1], videos[3:])
	items := playlistItems(kept, catalog.Origin{Source: boardYouTubeKey, Ref: playlist.Ref})

	ctrl.EXPECT().Play(mock.Anything, items, 1).Return(nil).Once()

	drain(t, m, send(m, keyCode(tea.KeyEnter)))
	assert.Nil(t, send(m, keyRune('a')), "an unavailable video is not queued either")

	warmed, _ := lister.seen()
	assert.NotContains(t, warmed, videos[1].Ref)
}

// heldIf returns the availability of a track that is unavailable when held is true.
//
// Parameters:
//   - held: whether the track is held back.
//
// Returns:
//   - catalog.Availability: [catalog.Unavailable] or [catalog.Available].
func heldIf(held bool) catalog.Availability {
	if held {
		return catalog.Unavailable
	}

	return catalog.Available
}

// heldSearcher is a SoundCloud source that searches as [library.Searcher] does, and whose
// listings keep the board's preview and blocked tracks.
type heldSearcher struct {
	library.Searcher
}

// The searcher reports the tracks it does not play in full.
var _ source.AvailabilityChecker = (*heldSearcher)(nil)

// Availability reports the board's preview and blocked tracks.
//
// Parameters:
//   - ref: the track.
//
// Returns:
//   - catalog.Availability: the track's availability, as the SoundCloud source's listings say of it.
func (*heldSearcher) Availability(ref string) catalog.Availability {
	return boardAvailability(boardSoundCloudKey, ref)
}

// TestSearchHeldBackRows covers the SoundCloud search board's tracks that do not play in full. The
// preview and the blocked track are dim throughout: title, uploader, label and length. Their
// labels, preview only and unavailable, end at column 111, a space left of the length's column. The
// tracks around them keep their colors.
func TestSearchHeldBackRows(t *testing.T) {
	t.Parallel()

	file := "testdata/design/search-120x36-soundcloud.txt"
	st := stateFor(file)
	vw := designView(t, file)
	pal := designtest.Palette(t)
	cv := render(120, 36, &st, &vw, pal)
	rows := strings.Split(cv.Plain(), "\n")

	dim := pal.Style(theme.TextDim, theme.Background, false)

	for _, held := range []struct {
		title, uploader, label string
		row                    int
	}{
		{title: "Massive Attack - Teardrop", uploader: "Massive Attack ", label: "preview only", row: 13},
		{title: "Teardrop (Mad Professor Mix)", uploader: "Mad Professor ", label: "unavailable", row: 17},
	} {
		title := columnOf(t, rows[held.row], held.title, 0)
		end := columnOf(t, rows[held.row], held.label, 0) + len(held.label) - 1
		assert.Equal(t, 111, end, "%s ends at column 111", held.label)

		for _, col := range []int{title, columnOf(t, rows[held.row], held.uploader, title+1), end, 116} {
			assert.Equal(t, dim, cv.StyleAt(col, held.row), "%s at column %d", held.label, col)
		}
	}

	assert.NotEqual(t, dim, cv.StyleAt(columnOf(t, rows[14], "Teardrop", 0), 14), "a track that plays keeps its colors")
}

// columnOf returns the column where text first shows on a row from column from on, failing the
// test when it does not show.
//
// Parameters:
//   - t: the test.
//   - row: the row, one rune a cell.
//   - text: the text.
//   - from: the first column to look from.
//
// Returns:
//   - int: the column.
func columnOf(t *testing.T, row, text string, from int) int {
	t.Helper()

	runes := []rune(row)

	for col := from; col < len(runes); col++ {
		if strings.HasPrefix(string(runes[col:]), text) {
			return col
		}
	}

	require.Failf(t, "text not on the row", "%q in %q", text, row)

	return 0
}

// TestSearchHeldBack covers the Search view checking the tracks a search found against what their
// source plays. A source's preview counts as held back, so the cursor starts past it. A source the
// TUI does not list holds nothing back.
func TestSearchHeldBack(t *testing.T) {
	t.Parallel()

	m, _, _ := searchModel(t)

	found := catalog.Results{Tracks: []catalog.Track{
		{Source: boardSoundCloudKey, Ref: boardPreviewRef, Title: "Teaser"},
		{Source: boardSoundCloudKey, Ref: "soundcloud:tracks:1", Title: "Night Drive"},
	}}

	held := &heldSearcher{Reply: library.AnswerWith(0, found, nil)}
	m.lineup.Add(&source.Connection{Searcher: held, Key: boardSoundCloudKey, Name: "SoundCloud", Status: source.StatusConnected, InSearch: true, Avail: held})

	assert.Equal(t, catalog.PreviewOnly, m.follower.Availability(boardSoundCloudKey, boardPreviewRef))
	assert.Equal(t, catalog.Available, m.follower.Availability(boardSoundCloudKey, "soundcloud:tracks:1"))
	assert.Equal(t, catalog.Available, m.follower.Availability("nowhere:1", boardPreviewRef))

	drain(t, m, send(m, tea.WindowSizeMsg{Width: 120, Height: 36}))
	searched(t, m, "t")
	send(m, keyCode(tea.KeyDown))

	assert.Equal(t, "Night Drive", focusedTitle(m.view.search), "the cursor starts past the preview")
}
