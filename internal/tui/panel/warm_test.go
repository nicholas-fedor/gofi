// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel_test

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// warmLister is a YouTube source's browser that warms its videos and records each warm.
//
// It lists no albums. It serves the first three of the YouTube board's playlists, each holding
// Liked Music's first twenty videos. It reports the videos a test marks unavailable.
type warmLister struct {
	*library.AlbumsBrowser

	// gone holds the refs of the videos marked unavailable.
	gone map[string]bool
	// playlists holds the playlists, in the account's order.
	playlists []catalog.Playlist
	// videos are the videos PlaylistTracks returns for any playlist.
	videos []catalog.Track
	// warmed records the refs warmed, in order.
	warmed []string
	// mu guards warmed, since the warms run outside the update loop.
	mu sync.Mutex
}

// heldSearcher is a SoundCloud source that searches as [library.Searcher] does, and whose
// listings keep the board's preview and blocked tracks.
type heldSearcher struct {
	library.Searcher
}

// The fakes serve the YouTube and SoundCloud sources.
//
// warmLister warms and lists playlists as the YouTube source does. heldSearcher reports the tracks
// the SoundCloud source does not play in full.
var (
	_ source.Warmer              = (*warmLister)(nil)
	_ source.PlaylistBrowser     = (*warmLister)(nil)
	_ source.AvailabilityChecker = (*heldSearcher)(nil)
)

// The SoundCloud search board's tracks that do not play in full.
const (
	// boardPreviewRef is the ref of the track SoundCloud plays only a preview of.
	boardPreviewRef = "soundcloud:tracks:902"
	// boardBlockedRef is the ref of the track SoundCloud does not play.
	boardBlockedRef = "soundcloud:tracks:906"
)

// Playlists returns the query's page of the playlists.
//
// Parameters:
//   - _: unused.
//   - q: the page.
//
// Returns:
//   - catalog.Page[catalog.Playlist]: the page, with every playlist counted in its total.
//   - error: nil.
func (w *warmLister) Playlists(_ context.Context, q catalog.PlaylistQuery) (catalog.Page[catalog.Playlist], error) {
	first := min(q.Offset, len(w.playlists))
	last := min(first+q.Limit, len(w.playlists))

	return catalog.Page[catalog.Playlist]{Items: w.playlists[first:last], Total: len(w.playlists)}, nil
}

// PlaylistTracks returns the videos.
//
// Returns:
//   - []catalog.Track: the videos.
//   - error: nil.
func (w *warmLister) PlaylistTracks(context.Context, string) ([]catalog.Track, error) {
	return slices.Clone(w.videos), nil
}

// Unavailable reports whether the test marked the video.
//
// Parameters:
//   - ref: the video.
//
// Returns:
//   - bool: whether it is marked.
func (w *warmLister) Unavailable(ref string) bool {
	return w.gone[ref]
}

// Warm records the warm.
//
// Parameters:
//   - _: unused.
//   - ref: the video.
//
// Returns:
//   - error: nil.
func (w *warmLister) Warm(_ context.Context, ref string) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.warmed = append(w.warmed, ref)

	return nil
}

// seen returns the refs warmed so far.
//
// Returns:
//   - []string: the warmed refs.
func (w *warmLister) seen() []string {
	w.mu.Lock()
	defer w.mu.Unlock()

	return slices.Clone(w.warmed)
}

// reset forgets the warms so far.
func (w *warmLister) reset() {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.warmed = nil
}

// Availability reports the board's preview and blocked tracks.
//
// Parameters:
//   - ref: the track.
//
// Returns:
//   - catalog.Availability: the track's availability, as the SoundCloud source's listings say of it.
func (*heldSearcher) Availability(ref string) catalog.Availability {
	switch ref {
	case boardPreviewRef:
		return catalog.PreviewOnly
	case boardBlockedRef:
		return catalog.Unavailable
	default:
		return catalog.Available
	}
}

// warmModel builds a 120x36 TUI over the board's local albums and a YouTube source that warms.
//
// The YouTube source lists playlists alone. The Playlists view is open on the detail of its first
// playlist. It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//   - gone: the refs of the videos marked unavailable.
//
// Returns:
//   - *rig.Rig: the rig.
//   - *warmLister: the source's browser.
func warmModel(t *testing.T, gone ...string) (*rig.Rig, *warmLister) {
	t.Helper()

	lister := &warmLister{
		AlbumsBrowser: rig.ListingBrowser(accountstest.YouTubeKey, 0, 0), gone: map[string]bool{},
		playlists: playliststest.YouTubePlaylistRows()[:3], videos: playliststest.LikedTracks()[:20], warmed: nil,
		mu: sync.Mutex{},
	}
	for _, ref := range gone {
		lister.gone[ref] = true
	}

	files := rig.ListingBrowser(source.LocalKey, 0, library.AlbumsCount)
	files.Listing = library.BoardAlbums()

	srcs := rig.Over(files, lister)
	srcs[0].Searcher = &library.Searcher{Reply: library.AnswerWith(0, catalog.Results{}, nil)}
	srcs[0].Status = source.StatusConnected

	youtube := &srcs[1]
	youtube.Lists, youtube.Warm = lister, lister
	youtube.Searcher = &library.Searcher{Reply: library.AnswerWith(0, catalog.Results{}, nil)}
	youtube.Key, youtube.Name, youtube.Kind, youtube.Label = accountstest.YouTubeKey, "YouTube", accounts.KindYouTube, "YouTube"
	youtube.Sorts, youtube.PlaylistsOnly = []catalog.AlbumSort{catalog.SortAdded}, true

	r := rig.New(t, &rig.Config{Sources: srcs, SignIn: &accountstest.Accounts{}})
	r.Size(120, 36)
	r.Press(panelview.TabPlaylists.Key(), keymap.Enter)
	require.Contains(t, r.Lines()[0], "gofi › Playlists › "+lister.playlists[0].Title, "the detail shows")

	return r, lister
}

// TestWarmPlaylist covers the first entry of a YouTube playlist's detail warming as the detail
// opens.
func TestWarmPlaylist(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		_, lister := warmModel(t)

		assert.Contains(t, lister.seen(), lister.videos[0].Ref, "the first entry warms as the detail opens")
	})
}

// TestCursorItem covers the item the warms follow:
//   - the row under the cursor of the Playlists view's detail.
//   - the entry under the Queue view's cursor.
//   - none while a dialog shows.
func TestCursorItem(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, lister := warmModel(t)

		lister.reset()
		r.Press("j")
		assert.Equal(t, []string{lister.videos[1].Ref}, lister.seen(), "the detail's row under the cursor warms")

		entries := []queue.Entry{
			{Item: queue.ItemOf(lister.videos[5]), ID: 1}, {Item: queue.ItemOf(lister.videos[6]), ID: 2},
		}

		r.Send(live.StateMsg(playback.State{Queue: entries, Current: 2, Status: playback.StatusPaused, Volume: 1}))
		r.Press(panelview.TabQueue.Key())
		require.Contains(t, cursorText(t, r, "Queue"), lister.videos[6].Title)

		lister.reset()
		r.Press("k")
		require.Contains(t, cursorText(t, r, "Queue"), lister.videos[5].Title)
		assert.Equal(t, []string{lister.videos[5].Ref}, lister.seen(), "the Queue view's entry under the cursor warms")

		// The first run's dialog shows no row, so the entry warms again once the dialog closes.
		lister.reset()
		r.Send(ask.WelcomeMsg{})
		require.Contains(t, r.Frame(), "Welcome", "the first run's dialog shows")
		assert.Empty(t, lister.seen())

		r.Press(keymap.Esc)
		require.NotContains(t, r.Frame(), "Welcome", "the first run's dialog closes")
		assert.Equal(t, []string{lister.videos[5].Ref}, lister.seen(), "the first run shows no row")
	})
}

// TestUnavailableRows covers a YouTube playlist's videos its source found unavailable.
//
// Their rows dim with unavailable in place of the channel. Playing the playlist leaves them out and
// starts from the next video that can play. So nothing asks for them.
func TestUnavailableRows(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		videos := playliststest.LikedTracks()[:20]
		r, lister := warmModel(t, videos[1].Ref, videos[2].Ref)
		playlist := lister.playlists[0]

		rows, lines := r.Rows(), r.Lines()
		at := slices.IndexFunc(lines, func(row string) bool { return strings.Contains(row, "  2  Glory Box") })
		require.GreaterOrEqual(t, at, 0)
		assert.Contains(t, lines[at], table.Unavailable)

		before, _, _ := strings.Cut(lines[at], "Glory Box")
		dim := designtest.SGR(designtest.Palette(t).Dim)
		assert.Equal(t, foreground(t, dim), foreground(t, designtest.CellStyle(t, rows[at], canvas.Width(before))),
			"the row dims")

		lister.reset()
		r.Update(r.Key("j"))

		kept := slices.Concat(videos[:1], videos[3:])
		items := make([]queue.Item, 0, len(kept))

		for i := range kept {
			item := queue.ItemOf(kept[i])

			item.From = catalog.Origin{Source: accountstest.YouTubeKey, Ref: playlist.Ref}
			items = append(items, item)
		}

		r.Ctrl.EXPECT().Play(mock.Anything, items, 1).Return(nil).Once()

		r.Press(keymap.Enter)

		// The controller expects no Add, so a video queued would fail the test.
		r.Press("a")

		assert.NotContains(t, lister.seen(), videos[1].Ref, "an unavailable video is not warmed")
	})
}

// TestSearchHeldBack covers the Search view checking the tracks a search found against what their
// source plays.
//
// A source's preview counts as held back, so the cursor starts past it. A track of a source the TUI
// does not list holds nothing back.
func TestSearchHeldBack(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, _ := searchModel(t)

		found := catalog.Results{Tracks: []catalog.Track{
			{Source: accountstest.SoundCloudKey, Ref: boardPreviewRef, Title: "Teaser"},
			{Source: accountstest.SoundCloudKey, Ref: "soundcloud:tracks:1", Title: "Night Drive"},
			{Source: "nowhere:1", Ref: boardPreviewRef, Title: "Elsewhere"},
		}}

		held := &heldSearcher{Reply: library.AnswerWith(0, found, nil)}
		r.Put(&source.Connection{
			Searcher: held, Avail: held, Key: accountstest.SoundCloudKey, Name: "SoundCloud", Status: source.StatusConnected,
			InSearch: true,
		})

		r.Size(120, 36)
		searched(t, r, "t")
		r.Update(r.Key(keymap.Down))

		text := r.Frame()
		assert.Regexp(t, `Teaser .* preview only`, text, "a preview counts as held back")
		assert.Contains(t, text, "Elsewhere")
		assert.NotRegexp(t, `Night Drive .* (preview only|unavailable)`, text)
		assert.NotRegexp(t, `Elsewhere .* (preview only|unavailable)`, text, "a source the TUI does not list holds nothing back")
		assert.Contains(t, cursorText(t, r, "Search"), "Night Drive", "the cursor starts past the preview")
	})
}
