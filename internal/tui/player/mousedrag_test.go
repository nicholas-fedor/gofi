// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package player_test

import (
	"fmt"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// notchApart is longer than the burst of steps a terminal reports for one notch of the wheel, so
// two steps a test sends this far apart are two notches.
const notchApart = 50 * time.Millisecond

// mouseRig returns a rig that plays the design state in a window of a size.
//
// The rig lists two sources. The local files list the design albums and hold the album detail's
// tracks. The server holds thirty albums. The rig is built inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - *rig.Rig: the rig.
func mouseRig(t *testing.T, width, height int) *rig.Rig {
	t.Helper()

	files := &library.AlbumsBrowser{
		Err: nil, ByArtist: nil, Listing: library.BoardAlbums(), Tracks: library.DetailTracks(), Queries: nil,
		AlbumCtxErrs: nil, Refs: nil, TrackCtxErrs: nil, Total: library.AlbumsCount, FailFrom: 0, Counted: false,
	}

	r := rig.New(t, &rig.Config{Sources: rig.Over(files, rig.ListingBrowser("server:1", 30, 30))})
	r.Size(width, height)
	r.Send(live.StateMsg(designtest.State()))

	return r
}

// barGlyph reports whether a cell draws part of the progress bar: the played part, the knob or
// the part still to play.
//
// Parameters:
//   - cell: the cell's text.
//
// Returns:
//   - bool: whether the cell is part of a bar.
func barGlyph(cell string) bool {
	return cell == style.GlyphFill || cell == style.GlyphKnob || cell == style.GlyphTrack
}

// cells returns the cells of a row of the frame, one text per column.
//
// Parameters:
//   - line: the row, as plain text.
//
// Returns:
//   - []string: the text of each cell.
func cells(line string) []string {
	var row []string

	for _, r := range line {
		row = append(row, string(r))

		for range canvas.Width(string(r)) - 1 {
			row = append(row, "")
		}
	}

	return row
}

// seekBar returns the cells of the progress bar on the rig's frame.
//
// The bar is the run of bar glyphs that holds the knob and one other cell or more. A frame with
// no bar fails the test.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - layout.Rect: the bar's cells.
func seekBar(t *testing.T, r *rig.Rig) layout.Rect {
	t.Helper()

	for at, line := range r.Lines() {
		row := cells(line)

		start := 0

		for col := range len(row) + 1 {
			if col < len(row) && barGlyph(row[col]) {
				continue
			}

			if col-start > 1 && slices.Contains(row[start:col], style.GlyphKnob) {
				return layout.Rect{Col: start, Row: at, Width: col - start, Height: 1}
			}

			start = col + 1
		}
	}

	require.Fail(t, "no progress bar on the frame")

	return layout.Rect{}
}

// cellAt returns the text of a cell of the rig's frame.
//
// Parameters:
//   - r: the rig.
//   - col: the cell's column.
//   - row: the cell's row.
//
// Returns:
//   - string: the cell's text.
func cellAt(r *rig.Rig, col, row int) string {
	return cells(r.Lines()[row])[col]
}

// columnPosition returns the position a column of the bar stands for in a track of a length.
//
// Each column is a step of the length over the bar's width. A column past either end stands for
// the bar's first or last column.
//
// Parameters:
//   - bar: the bar's cells.
//   - col: the column.
//   - length: the track's length.
//
// Returns:
//   - time.Duration: the position.
func columnPosition(bar *layout.Rect, col int, length time.Duration) time.Duration {
	cell := min(max(col-bar.Col, 0), bar.Width-1)

	return length * time.Duration(cell) / time.Duration(bar.Width)
}

// TestDragSeek covers dragging the progress bar from a press to a release.
//
// The press starts the drag. The bar and the elapsed time follow the pointer while it moves. A
// move past the bar's end keeps to the bar. The release seeks once to the position under it. The
// knob the frame draws for that position sits in the column released on.
func TestDragSeek(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := mouseRig(t, 120, 36)
		bar := seekBar(t, r)
		length := designtest.State().Duration
		shown := r.Lines()[bar.Row]

		r.Send(tea.MouseClickMsg{X: bar.Col + 10, Y: bar.Row, Button: tea.MouseLeft, Mod: 0})
		require.Equal(t, style.GlyphKnob, cellAt(r, bar.Col+10, bar.Row), "the press starts the drag")

		r.Send(tea.MouseMotionMsg{X: bar.Col + 60, Y: bar.Row + 1, Button: tea.MouseLeft, Mod: 0})

		at := columnPosition(&bar, bar.Col+60, length)
		assert.Contains(t, r.Lines()[bar.Row], format.Clock(at), "the elapsed time follows the drag")
		assert.Equal(t, style.GlyphKnob, cellAt(r, bar.Col+60, bar.Row), "the knob follows the drag")

		r.Send(tea.MouseMotionMsg{X: bar.Col + bar.Width + 9, Y: bar.Row, Button: tea.MouseLeft, Mod: 0})

		last := columnPosition(&bar, bar.Col+bar.Width-1, length)
		assert.Contains(t, r.Lines()[bar.Row], format.Clock(last), "the drag keeps to the bar")
		assert.Equal(t, style.GlyphKnob, cellAt(r, bar.Col+bar.Width-1, bar.Row), "the drag keeps to the bar")

		end := columnPosition(&bar, bar.Col+40, length)
		r.Ctrl.EXPECT().Seek(mock.Anything, end).Return(nil).Once()

		r.Send(tea.MouseReleaseMsg{X: bar.Col + 40, Y: bar.Row, Button: tea.MouseLeft, Mod: 0})
		assert.Equal(t, shown, r.Lines()[bar.Row], "the drag ends")
		assert.Contains(t, r.Lines()[bar.Row], format.Clock(designtest.State().Position), "the bar shows the state again")

		sought := designtest.State()
		sought.Position = end
		r.Send(live.StateMsg(sought))
		assert.Equal(t, style.GlyphKnob, cellAt(r, bar.Col+40, bar.Row), "the knob sits where the drag ended")
	})
}

// TestDragEndsOnPress covers a drag whose release never came.
//
// The next press ends the drag, and the release that follows asks for no seek.
func TestDragEndsOnPress(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := mouseRig(t, 120, 36)
		bar := seekBar(t, r)
		shown := r.Lines()[bar.Row]

		r.Send(tea.MouseClickMsg{X: bar.Col + 5, Y: bar.Row, Button: tea.MouseLeft, Mod: 0})
		require.Equal(t, style.GlyphKnob, cellAt(r, bar.Col+5, bar.Row), "the press starts the drag")

		r.Send(tea.MouseClickMsg{X: bar.Col + 5, Y: bar.Row - 10, Button: tea.MouseRight, Mod: 0})
		assert.Equal(t, shown, r.Lines()[bar.Row], "the press ends the drag")
		assert.Nil(t, r.Update(tea.MouseReleaseMsg{X: bar.Col + 5, Y: bar.Row, Button: tea.MouseLeft, Mod: 0}))
	})
}

// TestNoSeekWithoutLength covers the players that have no bar to seek along.
//
// The players are nothing current, a track whose length is not known, and a radio station, which
// draws the live row. A press on any cell of the Now playing panel starts no drag. A move after it
// leaves the frame as it was, and the release asks for no seek. The presses run no command, so no
// button of the panel reaches the controller.
func TestNoSeekWithoutLength(t *testing.T) {
	t.Parallel()

	station := playback.State{
		Queue: []queue.Entry{{ID: 1, Item: queue.Item{
			Source: source.RadioKey, Ref: "http://radio.example/stream", Title: "Groove Salad", Artist: "", Album: "",
			Year: 0, Duration: 0,
		}}},
		Current: 1, Status: playback.StatusPlaying, Volume: 1,
	}
	unknown := designtest.State()
	unknown.Duration = 0

	const width, height = 120, 36

	for name, st := range map[string]playback.State{"idle": {}, "no length": unknown, "station": station} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				r := mouseRig(t, width, height)
				r.Send(live.StateMsg(st))

				for row := height - layout.NowPlayingRows; row < height; row++ {
					for col := range width {
						time.Sleep(rig.ClickApart)
						r.Update(tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0})

						shown := r.Lines()

						r.Send(tea.MouseMotionMsg{X: (col + 7) % width, Y: row, Button: tea.MouseLeft, Mod: 0})
						assert.Equal(t, shown, r.Lines(), "the move from column %d of row %d", col, row)
						assert.Nil(t, r.Update(tea.MouseReleaseMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}),
							"the release at column %d of row %d", col, row)
					}
				}

				r.Ctrl.AssertNotCalled(t, "Seek", mock.Anything, mock.Anything)
			})
		})
	}
}

// TestWheelVolume covers the wheel over the volume at each window size that shows it.
//
// A step up turns the volume up 1% from the level a mute kept, which ends the mute. A step down a
// notch later turns it down 1%.
func TestWheelVolume(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{120, 36}, {80, 24}, {60, 12}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				r := mouseRig(t, size[0], size[1])

				mock.InOrder(
					r.Ctrl.EXPECT().SetMuted(mock.Anything, true).Return(nil).Once(),
					r.Ctrl.EXPECT().SetVolume(mock.Anything, designtest.VolumeNear(0.73)).Return(nil).Once(),
					r.Ctrl.EXPECT().SetVolume(mock.Anything, designtest.VolumeNear(0.71)).Return(nil).Once(),
				)

				r.Press(keymap.Mute)

				muted := designtest.State()
				muted.Muted = true
				r.Send(live.StateMsg(muted))

				col, row := r.Cell("× 72%")
				r.Send(tea.MouseWheelMsg{X: col, Y: row, Button: tea.MouseWheelUp, Mod: 0})

				r.Send(live.StateMsg(designtest.State()))
				time.Sleep(notchApart)
				r.Send(tea.MouseWheelMsg{X: col + 4, Y: row, Button: tea.MouseWheelDown, Mod: 0})
			})
		})
	}
}

// TestClickVolume covers a click on the volume at each window size that shows it.
//
// A click mutes, as m does, and the player shows the level the mute keeps. A second click unmutes.
func TestClickVolume(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{120, 36}, {80, 24}, {60, 12}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				r := mouseRig(t, size[0], size[1])
				col, row := r.Cell("♪ 72%")

				mock.InOrder(
					r.Ctrl.EXPECT().SetMuted(mock.Anything, true).Return(nil).Once(),
					r.Ctrl.EXPECT().SetMuted(mock.Anything, false).Return(nil).Once(),
				)

				r.ClickAlone(col, row)

				muted := designtest.State()
				muted.Muted = true
				r.Send(live.StateMsg(muted))
				require.Contains(t, r.Lines()[row], "× 72%", "the player shows the level a mute keeps")

				r.ClickAlone(col+2, row)
			})
		})
	}
}

// TestWheelSeekAndMiddle covers the wheel over the progress bar, which seeks 5 seconds on for a
// step up and back for a step down, and the middle button over the player, which plays or pauses
// as space does. A middle click on a row of the main panel adds the row to the queue instead.
func TestWheelSeekAndMiddle(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := mouseRig(t, 120, 36)
		st := designtest.State()

		mock.InOrder(
			r.Ctrl.EXPECT().Seek(mock.Anything, st.Position+5*time.Second).Return(nil).Once(),
			r.Ctrl.EXPECT().Seek(mock.Anything, st.Position-5*time.Second).Return(nil).Once(),
			r.Ctrl.EXPECT().Toggle(mock.Anything).Return(nil).Once(),
			r.Ctrl.EXPECT().Add(mock.Anything, mock.Anything).Return(nil).Once(),
		)

		col, row := r.Cell("━━━")
		r.Send(tea.MouseWheelMsg{X: col, Y: row, Button: tea.MouseWheelUp, Mod: 0})
		time.Sleep(notchApart)
		r.Send(tea.MouseWheelMsg{X: col, Y: row, Button: tea.MouseWheelDown, Mod: 0})

		title, titleRow := r.Cell("Dissolved Girl")
		r.Send(tea.MouseClickMsg{X: title, Y: titleRow, Button: tea.MouseMiddle, Mod: 0})
		r.Send(tea.MouseClickMsg{X: 60, Y: 10, Button: tea.MouseMiddle, Mod: 0})
		synctest.Wait()
	})
}
