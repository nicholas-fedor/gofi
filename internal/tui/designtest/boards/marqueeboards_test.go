// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/motion"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// marqueeTitle is the long title the marquee board plays, which the 80x24 player cuts.
const marqueeTitle = "Everything in Its Right Place (Live in Paris)"

// marqueeBoard builds the 80x24 board of the local files' albums with motion on and a long title
// playing. The title has rested 0.9 s and scrolled 0.5 s, four cells.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func marqueeBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := localAlbumsBoard()(t, board, width, height)
	r.HoldTimers()
	r.Send(motion.SettingMsg{On: true})
	r.Send(live.StateMsg(marqueeState()))
	time.Sleep(1400 * time.Millisecond)

	return r
}

// marqueeState returns the design state with Radiohead's long titled track playing in place of
// Dissolved Girl.
//
// Returns:
//   - live.StateMsg: the state.
func marqueeState() live.StateMsg {
	st := designtest.State()
	item := &st.Queue[st.Index()].Item
	item.Title, item.Artist, item.Album, item.Year = marqueeTitle, "Radiohead", "Kid A", 2000

	return live.StateMsg(st)
}

// TestMarqueeRests covers the long title at rest. It is cut short with "…" for 0.9 s, is back at
// rest once it has scrolled around, and is at rest while motion is off.
func TestMarqueeRests(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := localAlbumsBoard()(t, "compact-albums-80x24", 80, 24)
		r.HoldTimers()
		r.Send(motion.SettingMsg{On: true})
		r.Send(marqueeState())

		rest := "Everything in Its Right Plac…"
		assert.Contains(t, r.Screen().Frame().Plain(), rest, "the title rests cut short")

		// The round is 0.9 s at rest, and then the title and its gap, which are 48 cells at 125 ms
		// a cell.
		time.Sleep(900*time.Millisecond + 48*125*time.Millisecond)
		r.Send(motion.FrameMsg{})
		assert.Contains(t, r.Screen().Frame().Plain(), rest, "it rests again once around")

		time.Sleep(1400 * time.Millisecond)
		r.Send(motion.SettingMsg{On: false})
		assert.Contains(t, r.Screen().Frame().Plain(), rest, "with motion off, it rests")
		assert.NotContains(t, r.Screen().Frame().Plain(), "Place (Li", "nor does it scroll")
	})
}
