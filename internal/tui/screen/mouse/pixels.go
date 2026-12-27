// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mouse

import (
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/query"
)

// pixelStep is how far gofi has gone in having the terminal report the pointer in pixels.
type pixelStep int

// pointer is how the terminal reports the pointer, which is in whole cells, or in pixels once gofi
// has turned SGR-Pixels reports (DEC mode 1016) on.
type pointer struct {
	// cell is the size of a cell in pixels, or zero until the terminal tells it.
	cell uv.Size
	// y is the place of the last pointer report, in parts of a row.
	y scrollbar.Y
	// col is the column of the last pointer report.
	col int
	// row is the row of the last pointer report.
	row int
	// step is how far turning pixel reports on has gone.
	step pixelStep
	// turned reports whether gofi has turned pixel reports on in this terminal, which it undoes as it
	// leaves.
	turned bool
}

// pixelsMsg turns pixel reports on once the first frame has set up the terminal's mouse.
type pixelsMsg struct{}

// pixelsSwitch turns pixel reports on once the program writes it to the terminal.
type pixelsSwitch struct {
	// ptr is how the terminal reports the pointer once the switch is written.
	ptr *pointer
}

// How far turning pixel reports on has gone.
const (
	// pixelsUnasked is a terminal gofi has asked nothing yet.
	pixelsUnasked pixelStep = iota
	// pixelsAsked waits for the terminal's cell size and whether it knows SGR-Pixels reports.
	pixelsAsked
	// pixelsWaiting waits for the first frame before turning pixel reports on.
	pixelsWaiting
	// pixelsTurning has turned pixel reports on and waits for the terminal to say they are on.
	pixelsTurning
	// pixelsOn is a terminal that reports the pointer in pixels.
	pixelsOn
	// pixelsNone is a terminal that reports the pointer in whole cells only.
	pixelsNone
)

// pixelsWait is how long gofi waits to turn pixel reports on.
//
// The program sets up the terminal's mouse with its first frame, in the SGR cell encoding (DEC mode
// 1006). A terminal that keeps one encoding then forgets the pixel one, so pixel reports turn on
// after that frame.
const pixelsWait = 250 * time.Millisecond

// pixelsQuery asks the terminal for its cell size and then whether it knows SGR-Pixels reports. In
// that order, the size is known once the mode's report arrives.
const pixelsQuery = graphics.CellQuery + ansi.RequestModeMouseExtSgrPixel

// Probe asks the terminal for its cell size and whether it knows SGR-Pixels reports, while gofi
// takes the mouse. A terminal that knows them reports the pointer in pixels a moment later. A
// scrollbar drag then follows the pointer within a cell.
//
// Returns:
//   - tea.Cmd: the questions, or nil while ui.mouse is off.
func (m *Mouse) Probe() tea.Cmd {
	if !m.on {
		return nil
	}

	m.ptr.step = pixelsAsked

	return query.Terminal(pixelsQuery)
}

// UsesCellSize reports whether the terminal reports the pointer in pixels, which the cell size
// turns into cells.
//
// Returns:
//   - bool: whether it does.
func (m *Mouse) UsesCellSize() bool {
	return m.ptr.step == pixelsOn
}

// Filter readies the pointer's reports for the TUI.
//
// The program passes it every message before the TUI receives it, and it notes the cell size the
// terminal reports.
//
// While the terminal reports pixels, each report's place becomes its cell. A motion report that
// changes nothing the TUI shows is dropped. Such a report stays in its cell while no scrollbar is
// dragged, or leaves a dragged scrollbar's window as it is. One that moves a dragged scrollbar's
// window becomes the window.
//
// After Resume, every report is dropped until the answer about pixel reports arrives.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Msg: the message the TUI hears, or nil for none.
//
//nolint:ireturn // [tea.WithFilter] takes a filter that returns a tea.Msg.
func (m *Mouse) Filter(msg tea.Msg) tea.Msg {
	// Once the program has its terminal back, a report can be in cells or in pixels. Those after the
	// terminal's answer are in cells, since gofi asks right after its switch to cells.
	if _, ok := msg.(tea.MouseMsg); ok && m.ptr.step == pixelsAsked && m.ptr.turned {
		return nil
	}

	switch msg := msg.(type) {
	case uv.CellSizeEvent:
		m.ptr.cell = uv.Size(msg)
	case tea.MouseClickMsg:
		return tea.MouseClickMsg(m.ptr.cellOf(tea.Mouse(msg)))
	case tea.MouseReleaseMsg:
		return tea.MouseReleaseMsg(m.ptr.cellOf(tea.Mouse(msg)))
	case tea.MouseWheelMsg:
		return tea.MouseWheelMsg(m.ptr.cellOf(tea.Mouse(msg)))
	case tea.MouseMotionMsg:
		return m.motion(tea.Mouse(msg))
	default:
		// Every other message is passed to the TUI as it is.
	}

	return msg
}

// Farewell returns what turns pixel reports off as gofi leaves the terminal, or "" when they were
// never turned on.
//
// Returns:
//   - string: the sequence.
func (m *Mouse) Farewell() string {
	if !m.ptr.turned {
		return ""
	}

	return ansi.ResetModeMouseExtSgrPixel
}

// Resume starts pixel reports over after the program gets its terminal back. It ends a drag, whose release
// can have gone to what had the terminal meanwhile.
//
// The program then sets up the terminal's mouse in cells again. A terminal that keeps one encoding
// forgets the pixel one with that, and another would go on in pixels, so Resume puts both in cells.
//
// Returns:
//   - tea.Cmd: the loads of a dragged scrollbar's list, with the switch to cells and the questions unless
//     the terminal reports in cells only, or nil while ui.mouse is off.
func (m *Mouse) Resume() tea.Cmd {
	if !m.on {
		return nil
	}

	load := m.endDrags()

	if m.ptr.step == pixelsNone {
		return load
	}

	// The cell size stays, since an answer from before the terminal was handed over can still come.
	m.ptr.step = pixelsAsked

	return tea.Batch(load, query.Terminal(ansi.ResetModeMouseExtSgrPixel+ansi.SetModeMouseExtSgr+pixelsQuery))
}

// motion readies a motion report for the TUI.
//
// Parameters:
//   - at: the report.
//
// Returns:
//   - tea.Msg: the motion in cells, the dragged scrollbar's window, or nil for a move that stays in
//     its cell, or in its zone while nothing is dragged.
//
//nolint:ireturn // The report becomes one of several messages, or none.
func (m *Mouse) motion(at tea.Mouse) tea.Msg {
	from := tea.Mouse{X: m.ptr.col, Y: m.ptr.row, Button: tea.MouseNone, Mod: 0}

	at = m.ptr.cellOf(at)

	if m.bar.On() {
		if to, ok := m.bar.Move(m.ptr.y); ok {
			return barMoveMsg{to: to}
		}

		return nil
	}

	// Without a drag, a move only matters where it crosses into another zone. A move within one
	// lifts and follows nothing new, so it is not handed on to repaint the frame.
	if at.X == from.X && at.Y == from.Y || m.pointed && !m.drag.On() && m.sameZone(from, at) {
		return nil
	}

	return tea.MouseMotionMsg(at)
}

// pixelMsg takes the terminal's answers about pixel reports and the wait before turning them on.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the wait, or what turns pixel reports on, or nil.
//   - bool: whether the message was one of them.
func (m *Mouse) pixelMsg(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.ModeReportMsg:
		if msg.Mode != ansi.ModeMouseExtSgrPixel {
			return nil, false
		}

		return m.ptr.report(msg.Value), true
	case pixelsMsg:
		if m.ptr.step != pixelsWaiting {
			return nil, true
		}

		m.ptr.step, m.ptr.turned = pixelsTurning, true

		return query.Terminal(pixelsSwitch{ptr: &m.ptr}), true
	default:
		return nil, false
	}
}

// String returns the sequences the program writes to the terminal. They are "" when the TUI got its terminal
// back after the switch was sent, since Resume has put the terminal in cells and starts over.
//
// The program prints the switch between two updates of the TUI, so the step is the current one.
//
// Returns:
//   - string: the switch and the question whether pixel reports are on, or "".
func (s pixelsSwitch) String() string {
	if s.ptr.step != pixelsTurning {
		return ""
	}

	// The terminal replies to the question only after it has turned pixel reports on. A pointer report
	// that arrives before the reply is still in cells.
	return ansi.SetModeMouseExtSgrPixel + ansi.RequestModeMouseExtSgrPixel
}

// cellOf returns the cell of a pointer report and keeps its place. While the terminal reports
// pixels, the place is the report's pixel row and the cell is the one that pixel is in.
//
// Parameters:
//   - at: the report.
//
// Returns:
//   - tea.Mouse: the report, in cells.
func (p *pointer) cellOf(at tea.Mouse) tea.Mouse {
	if p.step != pixelsOn {
		p.y, p.col, p.row = scrollbar.Y{Pos: at.Y, Parts: 1}, at.X, at.Y

		return at
	}

	// Pixel reports count from 0, but the decoder takes one off them as it does off cells.
	x, y := at.X+1, at.Y+1

	at.X, at.Y = max(x/p.cell.Width, 0), max(y/p.cell.Height, 0)
	p.y, p.col, p.row = scrollbar.Y{Pos: y, Parts: p.cell.Height}, at.X, at.Y

	return at
}

// report takes the terminal's report of whether SGR-Pixels reports are on.
//
// Parameters:
//   - value: the report.
//
// Returns:
//   - tea.Cmd: the wait before turning pixel reports on, or nil.
func (p *pointer) report(value ansi.ModeSetting) tea.Cmd {
	switch p.step {
	case pixelsAsked:
		// This answers a question from before gofi turned pixel reports off.
		if p.turned && value == ansi.ModeSet {
			return nil
		}

		if value.IsNotRecognized() || p.cell.Width <= 0 || p.cell.Height <= 0 {
			p.step = pixelsNone

			return nil
		}

		p.step = pixelsWaiting

		return tea.Tick(pixelsWait, func(time.Time) tea.Msg { return pixelsMsg{} })
	case pixelsTurning:
		// Any other report leaves gofi in cells. It can be the answer to a question from before gofi turned
		// pixel reports on, with this one still to come.
		if value.IsSet() {
			p.step = pixelsOn
		}

		return nil
	default:
		return nil
	}
}
