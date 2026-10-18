// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/albumdetail"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// refChecker tells whether a playlist entry can still play by its ref: an entry whose ref starts
// with gone has lost its source, one whose ref starts with missing has lost its file, and every
// other entry can play.
type refChecker struct{}

// refChecker tells the TUI tests' entries apart.
var _ playlists.Checker = refChecker{}

// Check returns each item's availability by its ref.
func (refChecker) Check(_ context.Context, items []playback.Item) ([]playlists.Availability, error) {
	found := make([]playlists.Availability, 0, len(items))

	for i := range items {
		switch {
		case strings.HasPrefix(items[i].Ref, "gone"):
			found = append(found, playlists.SourceGone)
		case strings.HasPrefix(items[i].Ref, "missing"):
			found = append(found, playlists.Missing)
		default:
			found = append(found, playlists.Available)
		}
	}

	return found, nil
}

// ownLibrary returns gofi's own playlists in a database of the test's own, which tell the entries
// apart as refChecker does.
func ownLibrary(t *testing.T) *playlists.Library {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	lib := playlists.NewLibrary(db)
	lib.UseChecker(refChecker{})

	return lib
}

// ownEntries returns the entries of the gofi playlist of the tests: a local track, one whose
// server is gone, one whose file is missing, and another local track.
func ownEntries() []playback.Item {
	// entry builds an entry's item.
	entry := func(source, ref, title string) playback.Item {
		return playback.Item{Source: source, Ref: ref, Title: title, Artist: "Massive Attack", Album: "Mezzanine"}
	}

	return []playback.Item{
		entry(sources.LocalKey, "/music/angel.flac", "Angel"),
		entry("navidrome:9", "gone-1", "Risingson"),
		entry(sources.LocalKey, "missing-1", "Teardrop"),
		entry(sources.LocalKey, "/music/dissolved.flac", "Dissolved Girl"),
	}
}

// queuedEntries returns ownEntries as gofi's own playlist with an ID queues them: each names the
// playlist as where it was queued from.
func queuedEntries(id int64) []playback.Item {
	items := ownEntries()
	for i := range items {
		items[i].From = playlists.Origin(id)
	}

	return items
}

// ownModel builds the playlists tests' model with gofi's own playlists, one named Late Night
// holding ownEntries, and opens the Playlists view on them.
//
// Returns:
//   - *Model: the model.
//   - *mocks.MockControls: the controller mock, for setting expectations.
//   - *playlists.Library: gofi's own playlists.
func ownModel(t *testing.T) (*Model, *mocks.MockControls, *playlists.Library) {
	t.Helper()

	lib := ownLibrary(t)

	_, err := lib.Create(t.Context(), "Late Night")
	require.NoError(t, err)

	_, err = lib.Add(t.Context(), "Late Night", ownEntries())
	require.NoError(t, err)

	m, ctrl := playlistsModelWith(t, lib)
	pressAndLoad(t, m, tabPress(tabPlaylists))

	return m, ctrl, lib
}

// TestOwnPlaylists covers gofi's own playlists in the Playlists view: their source picker reads
// gofi, the table counts tracks and owns them by gofi, and the detail lists every entry with its
// source, those that cannot play dim and naming why.
func TestOwnPlaylists(t *testing.T) {
	t.Parallel()

	m, _, _ := ownModel(t)
	rows := splitFrame(m)

	assert.Contains(t, rows[fullTop], "╭─ Playlists 1 ──")
	assert.Contains(t, rows[fullTop], "source gofi ▾")
	assert.Contains(t, rows[fullTop+1], "Tracks     Length")
	assert.Contains(t, rows[fullTop+3], "Late Night")
	assert.Contains(t, rows[fullTop+3], "gofi")

	pressAndLoad(t, m, keyCode(tea.KeyEnter))

	detail := m.view.lists.detail
	require.NotNil(t, detail)
	require.Len(t, detail.entries, 4)
	assert.Equal(t, []string{localName, "source removed", "missing", localName}, detail.origins)

	frame := plainFrame(m)
	assert.Contains(t, splitFrame(m)[0], "gofi › Playlists › Late Night")
	assert.Contains(t, frame, "4 tracks")
	assert.Contains(t, frame, "Source")
	assert.Contains(t, frame, "source removed")

	pal := &m.palette
	assert.Equal(t, table.Styles{
		Primary: pal.Dim, Secondary: pal.Dim, Other: pal.Dim, Marker: pal.Dim,
		Favorite: pal.Style(theme.Accent, theme.Background, false),
	},
		albumdetail.TrackStyles(new(detailRow(detail, 1, "2", &playback.Item{})), pal), "an entry that cannot play is dim")
}

// TestOwnPlaylistPlay covers playing one of gofi's own playlists from its detail: enter plays the
// entries that can still play from the one under the cursor, or from the first after it that
// can, an entry that cannot play is not added, and a adds one that can.
func TestOwnPlaylistPlay(t *testing.T) {
	t.Parallel()

	m, ctrl, _ := ownModel(t)
	entries := queuedEntries(1)
	playable := []playback.Item{entries[0], entries[3]}

	pressAndLoad(t, m, keyCode(tea.KeyEnter))

	ctrl.EXPECT().Play(mock.Anything, playable, 0).Return(nil).Once()
	pressAndLoad(t, m, keyCode(tea.KeyEnter))

	pressAndLoad(t, m, keyRune('j'))
	ctrl.EXPECT().Play(mock.Anything, playable, 1).Return(nil).Once()
	pressAndLoad(t, m, keyCode(tea.KeyEnter))

	assert.Nil(t, press(t, m, keyRune('a')), "an entry whose source is gone is not added")

	pressAndLoad(t, m, keyRune('j'))
	pressAndLoad(t, m, keyRune('j'))
	ctrl.EXPECT().Add(mock.Anything, playable[1:]).Return(nil).Once()
	pressAndLoad(t, m, keyRune('a'))

	items, start := ownQueue(nil, 0)
	assert.Empty(t, items)
	assert.Equal(t, 0, start, "an empty playlist plays nothing")
}

// TestOwnPlaylistAdd covers a and A on the Playlists view's list of gofi's own playlists, which
// queue the entries that can still play, each with its own album and naming the playlist as where
// it was queued from.
func TestOwnPlaylistAdd(t *testing.T) {
	t.Parallel()

	m, ctrl, _ := ownModel(t)
	entries := queuedEntries(1)

	ctrl.EXPECT().Add(mock.Anything, []playback.Item{entries[0], entries[3]}).Return(nil).Once()
	pressAndLoad(t, m, keyRune('a'))
}

// TestPlaylistsChanged covers a command changing gofi's own playlists while the Playlists view
// lists them: a new playlist shows, a renamed one renames the open detail and its breadcrumb, and
// a deleted one closes it. The message changes nothing while the view lists another source.
func TestPlaylistsChanged(t *testing.T) {
	t.Parallel()

	m, _, lib := ownModel(t)

	_, err := lib.Create(t.Context(), "Kitchen Disco")
	require.NoError(t, err)

	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	pressAndLoad(t, m, keyRune('j'))
	drain(t, m, send(m, playlistsChangedMsg{}))
	assert.Contains(t, plainFrame(m), "Late Night", "the detail stays open")
	assert.Equal(t, 1, m.view.lists.detail.list.Pos.Cursor, "the detail keeps its cursor")

	_, err = lib.Rename(t.Context(), "Late Night", "Late Late Night")
	require.NoError(t, err)

	drain(t, m, send(m, playlistsChangedMsg{}))
	assert.Contains(t, splitFrame(m)[0], "gofi › Playlists › Late Late Night")

	_, err = lib.Delete(t.Context(), "Late Late Night")
	require.NoError(t, err)

	drain(t, m, send(m, playlistsChangedMsg{}))
	assert.Nil(t, m.view.lists.detail, "the deleted playlist's detail closes")
	assert.Contains(t, splitFrame(m)[fullTop], "╭─ Playlists 1 ──")
	assert.Contains(t, plainFrame(m), "Kitchen Disco")

	m.view.lists.key = boardYouTubeKey
	assert.Nil(t, m.playlistsChanged(), "another source lists nothing again")
}

// TestOwnSource covers the source of gofi's own playlists: none without a library, and one that
// lists playlists alone, connected, under gofi's name.
func TestOwnSource(t *testing.T) {
	t.Parallel()

	assert.Nil(t, ownSource(&Options{}))

	src := ownSource(&Options{Playlists: ownLibrary(t)})
	require.NotNil(t, src)
	assert.Equal(t, sources.PlaylistsKey, src.Key)
	assert.True(t, src.PlaylistsOnly)
	assert.Nil(t, src.Browser)
	assert.NotNil(t, src.Lists)
	assert.Equal(t, StatusConnected, src.Status)
}
