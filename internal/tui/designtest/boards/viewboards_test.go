// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"context"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// viewBoards returns how the rig builds the Queue and Now playing boards:
//   - the Queue board, with its queue opened on the playing entry and the cursor two entries down
//     on Black Milk. Black Milk, Glory Box and Kelly Watch the Stars are favorites.
//   - the help overlay over the Queue board.
//   - the Queue board with a right click on Teardrop, which opens its context menu.
//   - the Queue board with a right click below the queue, which opens the view's own menu.
//   - the Queue board with the three entries after Black Milk picked.
//   - the Now playing board, with the board's audio output and the play sent to Last.fm and
//     ListenBrainz.
//   - the help overlay over the Now playing board.
//
// Parameters:
//   - board: the board's name.
//
// Returns:
//   - boardBuild: the build, or nil.
//   - bool: whether board is one of them.
func viewBoards(board string) (boardBuild, bool) {
	switch board {
	case "queue-120x36":
		return queueBoard, true
	case "help-overlay-120x36-queue":
		return queueHelpBoard, true
	case "queue-120x36-context-menu":
		return queueContextBoard, true
	case "queue-120x36-panel-menu":
		return queuePanelMenuBoard, true
	case "queue-120x36-selection":
		return queueSelectionBoard, true
	case "now-playing-120x36":
		return nowPlayingBoard, true
	case "now-playing-120x36-lyrics":
		return nowPlayingLyricsBoard, true
	case "help-overlay-120x36-now-playing":
		return nowPlayingHelpBoard, true
	default:
		return nil, false
	}
}

// queuePanelMenuBoard builds the Queue board with a right click on the blank rows below the queue,
// which opens the Queue's own menu below the pointer.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func queuePanelMenuBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := queueBoard(t, board, width, height)
	r.RightClick(queueBlankCol, queueBlankRow)

	return r
}

// queueContextBoard builds the Queue board with a right click on Teardrop, the third entry,
// which moves the cursor there and opens the entry's context menu below the pointer.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func queueContextBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := queueBoard(t, board, width, height)
	r.RightClick(contextCol, queueContextRow)

	return r
}

// queueSelectionBoard builds the Queue board with 9 Mezzanine to 11 (Exchange) picked: t picks
// Mezzanine, shift and down pick the two after it, and the cursor goes back up to Black Milk.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func queueSelectionBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := queueBoard(t, board, width, height)
	r.Press(keymap.Down, keymap.Select, keymap.SelectDown, keymap.SelectDown)
	r.Press(keymap.Up, keymap.Up, keymap.Up)

	return r
}

// queueBoard builds the Queue board.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func queueBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	cfg := designConfig(t, designSources())
	st := designtest.QueueState()

	for _, entry := range st.Queue {
		if slices.Contains(designtest.QueueFavorites, entry.Item.Title) {
			fav, err := favorites.Resolve(t.Context(), nil, nil, &favorites.Subject{Play: &entry.Item})
			require.NoError(t, err)

			_, err = cfg.Favorites.Toggle(t.Context(), []favorites.Favorite{fav})
			require.NoError(t, err)
		}
	}

	r := openBoard(t, board, width, height, cfg)
	countServer(r)
	r.Press(panelview.TabQueue.Key())
	r.Press(repeat(keymap.Down, designtest.QueueCursor-designtest.QueuePlaying)...)

	return r
}

// queueHelpBoard builds the help overlay board over the Queue board.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func queueHelpBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := queueBoard(t, board, width, height)
	r.Press(keymap.Help)

	return r
}

// nowPlayingBoard builds the Now playing board.
//
// The playback snapshot includes the audio output, and the scrobbler reports the play sent to both
// services.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func nowPlayingBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	return nowPlayingOver(t, board, width, height, designSources())
}

// nowPlayingHelpBoard builds the help overlay board over the Now playing board.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func nowPlayingHelpBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := nowPlayingBoard(t, board, width, height)
	r.Press(keymap.Help)

	return r
}

// nowPlayingLyricsBoard builds the Now playing board on its lyrics page, with Navidrome giving the
// board's synced lyrics. At 2:07 the line sung is the fifteenth.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func nowPlayingLyricsBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	srcs := designSources()
	srcs[2].Lyrics = func(context.Context, *catalog.Track) (catalog.Lyrics, error) {
		return designtest.BoardLyrics(), nil
	}

	r := nowPlayingOver(t, board, width, height, srcs)
	r.Press(keymap.ViewToggle)

	return r
}

// nowPlayingOver builds the Now playing board over the sources the TUI lists: Navidrome's
// Dissolved Girl playing at 2:07 with both scrobbling services sent, and the view open on its
// details.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//   - srcs: the sources the TUI lists.
//
// Returns:
//   - *rig.Rig: the TUI.
func nowPlayingOver(t *testing.T, board string, width, height int, srcs []source.Connection) *rig.Rig {
	t.Helper()

	r := openBoard(t, board, width, height, designConfig(t, srcs))
	countServer(r)

	st := designtest.NowPlayingState()
	st.Output = designtest.NowPlayingOutput

	r.Send(live.StateMsg(st))
	r.Send(live.ScrobbleMsg(*designtest.ScrobbleReport(&st, scrobble.PlaySent, scrobble.PlaySent)))
	r.Press(keymap.NowPlaying)

	return r
}
