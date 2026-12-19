// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package screen

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/frame"
)

// Frame draws the current frame. While the progress bar is dragged, the bar and the elapsed time
// show the position under the pointer, which the release seeks to.
//
// Returns:
//   - *canvas.Canvas: the frame, with its zones, which the next frame draws over.
func (m *Model) Frame() *canvas.Canvas {
	st := *m.state
	if pos, ok := m.mouse.Dragged(); ok {
		st.Position = pos
	}

	pal := m.themes.Palette()

	// Every frame uses the same canvas, since the frame drawn on it before has been rendered by
	// now.
	if m.canvas == nil {
		m.canvas = canvas.New(m.width, m.height, pal.Base)
		m.canvas.MoveWith(m.motion)
	} else {
		m.canvas.Reset(m.width, m.height, pal.Base)
	}

	frame.Draw(m.canvas, m.regions.Values(&st, pal), pal)

	zones := m.canvas.Zones()
	if cells, ok := m.mouse.Hovered(zones); ok {
		m.canvas.RestyleArea(cells, pal.Lift)
	}

	if cut, ok := m.mouse.Unfolded(zones, m.canvas.Cuts()); ok {
		style.DrawUnfolded(m.canvas, &cut, pal)
	}

	return m.canvas
}

// View draws the current frame: the one the last update drew, or else a new one. It changes
// nothing: the update loop keeps the frame's zones.
//
// Returns:
//   - tea.View: the frame in the alternate screen, with the window title, the reports of the
//     terminal's focus, and a report of every move of the pointer while ui.mouse is on. The
//     terminal's cursor shows at the frame's caret as a blinking bar, and hides without one.
func (m *Model) View() tea.View {
	drawn := m.drawn
	if drawn == nil {
		drawn = m.Frame()
	}

	out := tea.NewView(drawn.Render())

	out.AltScreen = true
	out.ReportFocus = true
	out.WindowTitle = appName

	if m.mouse.On() {
		out.MouseMode = tea.MouseModeAllMotion
	}

	if caret, ok := drawn.Caret(); ok {
		out.Cursor = tea.NewCursor(caret.Col, caret.Row)
		out.Cursor.Shape = tea.CursorBar
		out.Cursor.Color = m.themes.Palette().CaretColor()
	}

	if item, ok := m.state.NowPlaying(); ok {
		out.WindowTitle = format.Printable(item.Title, "") + style.Separator + appName
	}

	return out
}

// keepFrame draws the frame the model now shows and keeps what the next messages need of it. It
// keeps the frame's zones, which the next mouse message is looked up in, and the sixel images it
// places. It keeps the frame too, for View to render. While ui.mouse is off, the terminal sends no
// mouse message and the model keeps no zones. While covers draw otherwise than as sixel, the frame
// places no image.
//
// Returns:
//   - tea.Cmd: the frame the next move of a scrolling title needs, or nil.
func (m *Model) keepFrame() tea.Cmd {
	sixel := m.art.Protocol() == graphics.Sixel
	mouseOn := m.mouse.On()

	m.art.ShowSixels(nil)

	cv := m.Frame()

	m.drawn = cv

	if mouseOn {
		m.mouse.Keep(cv.Zones(), cv.Cuts())
	}

	if sixel {
		m.art.ShowSixels(cv.Pictures())
	}

	return m.motion.Drawn()
}

// frameLoads returns what the frame on screen asks for: the covers it shows, the player's control
// icons, which of its rows are favorites, the sixel pictures a resize paints again and the covers
// to keep warm. While a drag moves a scrollbar's thumb, the covers wait for the thumb to rest,
// since each is read from a file or a server.
//
// Parameters:
//   - msg: the message the update handled.
//
// Returns:
//   - tea.Cmd: the loads, or nil.
func (m *Model) frameLoads(msg tea.Msg) tea.Cmd {
	th := m.themes.Palette().Theme
	icons, sixels, warm := m.art.DrawControlIcons(th), m.art.PlanSixels(msg), m.panel.FollowWarm(m.dialogs.Covers())

	marks := m.panel.LoadMarks(m.state)

	if m.mouse.Scrolling() {
		return tea.Batch(icons, marks, sixels, warm)
	}

	return tea.Batch(m.regions.LoadArt(m.width, m.height, m.state, th), icons, marks, sixels, warm)
}
