// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestSourcesFocused covers the focused source and the list:
//   - the cursor is kept on the list as sources leave it.
//   - an empty list has no focused source.
//   - the sources the cards show.
func TestSourcesFocused(t *testing.T) {
	t.Parallel()

	s := testState(t, boardList(&accountstest.TestedServer{Err: nil, Tests: 0}))
	s.cursor = 9

	src, ok := s.focusedSource()
	require.True(t, ok)
	assert.Equal(t, accountstest.PlexKey, src.Key)
	assert.Equal(t, 3, s.cursor)

	empty := testState(t, nil)
	empty.cursor = 2

	_, ok = empty.focusedSource()
	assert.False(t, ok)
	assert.Zero(t, empty.cursor)

	_, ok = s.Focused()
	assert.False(t, ok, "no card is a row the shared keys act on")
	assert.Empty(t, s.Marked(nil), "the view shows no favorite's mark")
	assert.Nil(t, s.Art(layout.Rect{}), "the view shows no cover")
	assert.Equal(t, []string{Title}, s.Crumbs())
	assert.False(t, s.Typing())

	for _, key := range []string{keymap.Test, keymap.InSearch, keymap.Remove, "enter"} {
		cmd, taken := empty.Key(key, "")
		assert.True(t, taken)
		assert.Nil(t, cmd, "%s does nothing without sources", key)
	}

	assert.Empty(t, empty.removing)

	assert.Len(t, s.Sources(), 4)
	assert.Equal(t, 3, s.cursor)
}

// TestServer covers the address and user of a server's account as the board's admin reads them,
// and blanks for a key the details do not hold.
func TestServer(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)

	assert.Equal(t, serverAccount{URL: "https://jellyfin.home.lan", User: "nick", Method: ""}, s.details.servers[accountstest.JellyfinKey])
	assert.Equal(t, serverAccount{URL: "", User: "", Method: ""}, s.details.servers["nowhere:1"])
}

// TestPolling covers the copy of a folder gofi checks on a timer.
func TestPolling(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "checking every 15 min", sourcecard.Polling(15))
}

// TestLocalActivity covers what the local files are doing as the scans and the watch report it:
//   - a scan's progress.
//   - the watch's folders, its checks in whole minutes and a missing folder.
//   - Local handing back a copy of the folders.
func TestLocalActivity(t *testing.T) {
	t.Parallel()

	s := testState(t, boardList(&accountstest.TestedServer{Err: nil, Tests: 0}))
	folders := []source.WatchedFolder{{Root: "/mnt/nas/music", State: source.FolderMissing}}

	s.Scan(true, 62)
	assert.Equal(t, sourcecard.LocalActivity{
		Folders: nil, Percent: 62, Poll: 0, Scanning: true, Watching: false, Missing: false,
	}, s.Local())

	s.Scan(false, 100)
	s.Watch(&source.WatchStatus{Folders: folders, PollEvery: 15 * time.Minute, Watching: false, Missing: true})

	local := s.Local()
	assert.Equal(t, sourcecard.LocalActivity{
		Folders: folders, Percent: 100, Poll: 15, Scanning: false, Watching: false, Missing: true,
	}, local)

	local.Folders[0].Root = "/elsewhere"
	assert.Equal(t, "/mnt/nas/music", s.Local().Folders[0].Root, "Local hands back a copy")

	folders[0].Root = "/elsewhere"
	assert.Equal(t, "/mnt/nas/music", s.Local().Folders[0].Root, "Watch keeps a copy")
}

// TestBadge covers the status the Settings view shows for a source, as its card does: the scan
// for the local files, and a server's last call or its running test.
func TestBadge(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)
	list := s.Sources()

	assert.Equal(t, sourcecard.Badge{Mark: style.GlyphStatus, Word: "scanning 62%", Tone: theme.Accent}, s.Badge(&list[0]))
	assert.Equal(t, sourcecard.Badge{Mark: style.GlyphSignIn, Word: sourcecard.NotLinkedCopy, Tone: theme.Warning}, s.Badge(&list[3]))

	s.testing[accountstest.JellyfinKey] = struct{}{}
	assert.Equal(t, sourcecard.Badge{Mark: style.GlyphLoading, Word: sourcecard.CheckingCopy, Tone: theme.Accent}, s.Badge(&list[1]))
	assert.Equal(t, "in search", list[1].SearchWord())
	assert.Equal(t, "not in search", list[3].SearchWord())
}
