// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"context"
	"errors"
	"image/color"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	viewmocks "github.com/nicholas-fedor/gofi/internal/tui/panel/view/mocks"
)

// calledMsg is what the test's call delivers when the controller call fails.
type calledMsg struct {
	// err is the call's failure.
	err error
}

// deleteAskedMsg is what the test's ask before a delete delivers.
type deleteAskedMsg struct {
	// playlist is the playlist's row.
	playlist catalog.Playlist
}

// favoriteRefs marks the tracks whose Refs it holds as favorites.
type favoriteRefs map[string]bool

// noCovers has loaded no cover.
type noCovers struct{}

// rig is a playlist detail with its rows landed and the player its keys and clicks drive.
type rig struct {
	// d is the detail.
	d *Detail
	// ctrl is the player mock.
	ctrl *viewmocks.MockPlayer
	// lib is gofi's own playlists the detail edits, or nil.
	lib *playliststest.PlaylistLibrary
}

// Main panel of the full layout at 120x36, border included.
const (
	// fullWidth is the width of the full layout's main panel.
	fullWidth = 96
	// fullHeight is the height of the full layout's main panel.
	fullHeight = 29
)

// Refs of the SoundCloud tracks of the tests that do not play in full.
const (
	// previewRef is a track SoundCloud serves as a preview alone.
	previewRef = "soundcloud:tracks:preview"
	// blockedRef is a track SoundCloud blocks.
	blockedRef = "soundcloud:tracks:blocked"
)

// errRefused is the failure the tests give a source or a library.
var errRefused = errors.New("refused")

// The fakes serve the detail.
var (
	_ view.Marks  = favoriteRefs{}
	_ view.Covers = noCovers{}
)

// Album reports whether the album's Ref is held.
//
// Parameters:
//   - album: the album.
//
// Returns:
//   - bool: whether it is.
func (f favoriteRefs) Album(album *catalog.Album) bool {
	return f[album.Ref]
}

// Artist reports no artist as a favorite.
//
// Returns:
//   - bool: always false.
func (favoriteRefs) Artist(*catalog.Artist) bool {
	return false
}

// Queued reports whether the item's Ref is held.
//
// Parameters:
//   - item: the item.
//
// Returns:
//   - bool: whether it is.
func (f favoriteRefs) Queued(item *queue.Item) bool {
	return f[item.Ref]
}

// Track reports whether the track's Ref is held.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - bool: whether it is.
func (f favoriteRefs) Track(track *catalog.Track) bool {
	return f[track.Ref]
}

// Cover returns no cover, which makes the placeholder show.
//
// Returns:
//   - *artwork.Tile: always nil.
func (noCovers) Cover(string, string, artwork.TileSize, color.Color) *artwork.Tile { return nil }

// youtubeLister returns the YouTube board's playlists, each with Liked Music's videos.
//
// Returns:
//   - *playliststest.PlaylistLister: the lister.
func youtubeLister() *playliststest.PlaylistLister {
	return &playliststest.PlaylistLister{Listing: playliststest.YouTubePlaylistRows(), Tracks: playliststest.LikedTracks()}
}

// ownLister returns gofi's own lists as the gofi boards list them, with the boards' favorites and
// plays.
//
// Returns:
//   - *playliststest.PlaylistLister: the lister.
func ownLister() *playliststest.PlaylistLister {
	return &playliststest.PlaylistLister{
		Listing: playliststest.OwnPlaylistRows(), Favs: playliststest.BoardFavorites(), Plays: playliststest.BoardPlays(),
	}
}

// ownLibrary returns gofi's own playlists, of which Late Night holds its boards' entries.
//
// Returns:
//   - *playliststest.PlaylistLibrary: the playlists.
func ownLibrary() *playliststest.PlaylistLibrary {
	return &playliststest.PlaylistLibrary{
		Rows: map[int64][]playlists.Entry{playliststest.LateNightID: playliststest.LateNightEntries()},
	}
}

// sourceName names a source as the sidebar lists it.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - string: its name.
func sourceName(key string) string {
	switch kind, _, _ := strings.Cut(key, ":"); kind {
	case source.LocalKey:
		return "Local"
	case source.RadioKey:
		return "Internet radio"
	case "youtube":
		return "YouTube"
	case "subsonic":
		return "Navidrome"
	default:
		return kind
	}
}

// testCall runs a controller call at once under the test's context.
//
// It delivers a calledMsg when the call fails.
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
			err := fn(t.Context())
			if err != nil {
				return calledMsg{err: err}
			}

			return nil
		}
	}
}

// settled runs a command and every command it leads to, and returns the messages they deliver.
//
// Parameters:
//   - t: the test.
//   - cmd: the first command, or nil.
//
// Returns:
//   - []tea.Msg: the messages, in order.
func settled(t *testing.T, cmd tea.Cmd) []tea.Msg {
	t.Helper()

	pending := []tea.Cmd{cmd}

	var msgs []tea.Msg

	for len(pending) > 0 {
		next := pending[0]
		pending = pending[1:]

		if next == nil {
			continue
		}

		switch msg := next().(type) {
		case nil:
			// The command delivered nothing.
		case tea.BatchMsg:
			pending = append(pending, msg...)
		default:
			msgs = append(msgs, msg)
		}
	}

	return msgs
}

// testDeps returns what the tests' details edit, play, and name:
//   - gofi's own playlists in lib.
//   - the stations in kept.
//   - the sources' names, and the kinds of source the drivers declare.
//   - an ask before a delete that delivers a deleteAskedMsg.
//   - an edit that runs at once and delivers its EditedMsg.
//
// Parameters:
//   - t: the test.
//   - lib: gofi's own playlists, or nil for none.
//   - kept: the kept stations, or nil for none.
//
// Returns:
//   - *Deps: the dependencies.
func testDeps(t *testing.T, lib Library, kept StationFinder) *Deps {
	t.Helper()

	return &Deps{
		Library: lib, Stations: kept, SourceName: sourceName, Kinds: &accounts.Accounts{},
		AskDelete: func(playlist catalog.Playlist) tea.Cmd {
			return func() tea.Msg { return deleteAskedMsg{playlist: playlist} }
		},
		Edit: func(change func(ctx context.Context) error) tea.Cmd {
			return func() tea.Msg { return EditedMsg{Err: change(t.Context())} }
		},
	}
}

// newRig returns the detail of a playlist fitted to the full layout's main panel, with its rows
// loaded and stored.
//
// Parameters:
//   - t: the test.
//   - playlist: the playlist.
//   - rows: where its rows load from.
//   - deps: the detail's dependencies.
//
// Returns:
//   - *rig: the rig.
func newRig(t *testing.T, playlist *catalog.Playlist, rows *Rows, deps *Deps) *rig {
	t.Helper()

	r := &rig{d: nil, ctrl: viewmocks.NewMockPlayer(t), lib: nil}
	r.d = New(playlist, &view.Runtime{
		Ctx: t.Context(), Player: r.ctrl, Call: testCall(t), Now: playliststest.RecentNow,
	}, deps)
	r.d.Resize(fullHeight)

	msg, ok := r.d.Reload(t.Context(), 1, rows)().(TracksMsg)
	require.True(t, ok)
	require.True(t, r.d.Land(&msg))
	require.True(t, r.d.Loaded())

	return r
}

// likedRig returns Liked Music's detail, as the playlist board shows it, with its 412 videos loaded
// and the cursor on the first.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rig: the rig.
func likedRig(t *testing.T) *rig {
	t.Helper()

	liked := playliststest.YouTubePlaylistRows()[0]

	return newRig(t, &liked, &Rows{Builtins: nil, Own: nil, Lists: youtubeLister()}, testDeps(t, nil, nil))
}

// builtinRig returns the detail of one of gofi's own lists. That is Favorites at row 0, Recently
// played at row 1, or Late Night at playliststest.OwnCursor.
//
// gofi's own playlists are those ownLibrary returns, and it keeps no stations.
//
// Parameters:
//   - t: the test.
//   - row: the row of the list.
//
// Returns:
//   - *rig: the rig.
func builtinRig(t *testing.T, row int) *rig {
	t.Helper()

	return stationsRig(t, row, nil)
}

// stationsRig returns the detail of one of gofi's own lists, as builtinRig does, which plays the
// stations in kept.
//
// Parameters:
//   - t: the test.
//   - row: the row of the list.
//   - kept: the kept stations, or nil for none.
//
// Returns:
//   - *rig: the rig.
func stationsRig(t *testing.T, row int, kept StationFinder) *rig {
	t.Helper()

	lister, lib := ownLister(), ownLibrary()
	playlist := playliststest.OwnPlaylistRows()[row]

	r := newRig(t, &playlist, &Rows{Builtins: lister, Own: lib, Lists: lister}, testDeps(t, lib, kept))
	r.lib = lib

	return r
}

// serverRig returns the detail of a server playlist whose source changes its playlists through
// editor. The playlist holds tracks a, b, a, and c, with the cursor on the first.
//
// Parameters:
//   - t: the test.
//   - smart: whether the playlist is smart.
//   - readOnly: whether the user cannot change the playlist.
//   - editor: the source's editor, or nil for a source without one.
//
// Returns:
//   - *rig: the rig.
func serverRig(t *testing.T, smart, readOnly bool, editor *playliststest.PlaylistEditor) *rig {
	t.Helper()

	tracks := []catalog.Track{
		{Source: "subsonic:3", Ref: "a", Title: "Angel"},
		{Source: "subsonic:3", Ref: "b", Title: "Roads"},
		{Source: "subsonic:3", Ref: "a", Title: "Angel"},
		{Source: "subsonic:3", Ref: "c", Title: "Teardrop"},
	}
	playlist := catalog.Playlist{
		Source: "subsonic:3", Ref: "pl", Title: "Night", Owner: "nick", Count: len(tracks), Duration: 0,
		Smart: smart, ReadOnly: readOnly,
	}

	deps := testDeps(t, nil, nil)
	if editor != nil {
		deps.Editor = editor
	}

	return newRig(t, &playlist, &Rows{Builtins: nil, Own: nil, Lists: &playliststest.PlaylistLister{Tracks: tracks}}, deps)
}

// soundCloudAvailability reports the preview and the blocked track.
//
// Parameters:
//   - ref: the track's ref.
//
// Returns:
//   - catalog.Availability: how much of it plays.
func soundCloudAvailability(_, ref string) catalog.Availability {
	switch ref {
	case previewRef:
		return catalog.PreviewOnly
	case blockedRef:
		return catalog.Unavailable
	default:
		return catalog.Available
	}
}

// soundCloudDetail returns the detail of a SoundCloud account's Likes, whose first track is a
// preview and whose second is blocked.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Detail: the detail.
func soundCloudDetail(t *testing.T) *Detail {
	t.Helper()

	likes := catalog.Playlist{Source: accounts.SoundCloudKey, Ref: "likes", Title: "Likes", Owner: "nick"}
	d := New(&likes, &view.Runtime{Gone: soundCloudAvailability, Call: testCall(t)}, testDeps(t, nil, nil))
	d.list.Tracks = []catalog.Track{
		{
			Source: accounts.SoundCloudKey, Ref: previewRef, Title: "Teaser", Artist: "label",
			Duration: designtest.MinSec(0, 30),
		},
		{
			Source: accounts.SoundCloudKey, Ref: blockedRef, Title: "Locked Away", Artist: "label",
			Duration: designtest.MinSec(4, 0),
		},
		{Source: accounts.SoundCloudKey, Ref: "soundcloud:tracks:1", Title: "Night Drive", Artist: "coastals"},
	}
	d.list.Loaded = true

	return d
}
