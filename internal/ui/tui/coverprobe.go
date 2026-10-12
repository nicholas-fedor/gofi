// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/graphics"
)

// coverGraphics holds how the terminal draws covers: the ui.cover_art setting, where gofi runs,
// what the terminal answered the probe, and the protocol they pick.
type coverGraphics struct {
	// answers holds what the terminal answered the probe so far.
	answers graphics.Answers
	// mode is the ui.cover_art setting.
	mode graphics.Mode
	// protocol is the protocol covers draw with, or 0 until the probe settles.
	protocol graphics.Protocol
	// term is where gofi runs, once the program's environment arrives.
	term graphics.Terminal
	// env reports the program's environment arrived, so term is known.
	env bool
	// asked reports the probe went to the terminal.
	asked bool
	// settled reports the probe has every answer it will get, or needs none.
	settled bool
}

// probeWaitMsg ends a probe the terminal has not finished answering, as one that cannot pass
// tmux's passthrough never does.
type probeWaitMsg struct{}

// coverArtMsg reports the ui.cover_art setting after a change of the settings, such as through
// the Settings view or gofi config set.
type coverArtMsg struct {
	// mode is the ui.cover_art value.
	mode string
}

// coverArtKey is the setting of how covers draw.
const coverArtKey = "ui.cover_art"

// probeWait is how long the probe waits for the terminal's last answer. A terminal answers in
// a few milliseconds, inside tmux too.
const probeWait = time.Second

// newCoverGraphics returns the cover graphics of a TUI that knows nothing of its terminal yet,
// under the auto mode.
//
// Returns:
//   - coverGraphics: the cover graphics.
func newCoverGraphics() coverGraphics {
	return coverGraphics{
		answers: graphics.NewAnswers(false), term: graphics.Terminal{Tmux: false, Hidden: false},
		mode: graphics.Auto, protocol: 0, env: false, asked: false, settled: false,
	}
}

// graphicsMsg handles what finds how the terminal draws covers: the program's environment,
// which starts the probe, the terminal's answers, the end of the wait for them, and the
// ui.cover_art setting after a change.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the probe and its wait, or nil.
//   - bool: whether the message was one of them.
func (m *Model) graphicsMsg(msg tea.Msg) (tea.Cmd, bool) {
	if m.view.artwork == nil {
		return nil, false
	}

	gfx := &m.view.artwork.gfx

	switch msg := msg.(type) {
	case tea.EnvMsg:
		gfx.term, gfx.env = graphics.TerminalOf(msg.Getenv), true

		return m.askTerminal(), true
	case coverArtMsg:
		gfx.mode = graphics.ParseMode(msg.mode)

		return m.askTerminal(), true
	case probeWaitMsg:
		if !gfx.settled {
			m.settleGraphics()
		}

		return nil, true
	case sixelPaintMsg:
		return m.paintSixels(msg), true
	default:
		return nil, m.answerMsg(msg)
	}
}

// answerMsg takes in one of the terminal's answers to the probe. The primary device attributes
// that end the probe settle it.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - bool: whether the message was an answer.
func (m *Model) answerMsg(msg tea.Msg) bool {
	answers := &m.view.artwork.gfx.answers

	switch msg := msg.(type) {
	case uv.KittyGraphicsEvent:
		answers.Graphics(msg.Options.ID, string(msg.Payload))

		if msg.Options.ID != graphics.ProbeID {
			m.log.Debug().Int("image", msg.Options.ID).Bytes("answer", msg.Payload).
				Msg("kitty graphics refused an image")
		}
	case tea.TerminalVersionMsg:
		answers.Version(msg.Name)
	case uv.CellSizeEvent:
		answers.CellSize(msg.Width, msg.Height)
	case uv.PrimaryDeviceAttributesEvent:
		if answers.Attributes(msg) {
			m.settleGraphics()
		}
	default:
		return false
	}

	return true
}

// askTerminal sends the probe the first time the setting and the environment call for it, and
// otherwise picks the protocol again from what is known. A terminal is not asked while covers
// draw as blocks, nor inside a multiplexer the probe cannot see through.
//
// Returns:
//   - tea.Cmd: the probe and its wait, or nil.
func (m *Model) askTerminal() tea.Cmd {
	gfx := &m.view.artwork.gfx

	switch {
	case !gfx.env:
		return nil
	case gfx.asked:
		if gfx.settled {
			m.pickGraphics()
		}

		return nil
	case gfx.mode == graphics.ForceBlocks, gfx.term.Hidden:
		m.settleGraphics()

		return nil
	default:
		gfx.asked, gfx.settled = true, false
		gfx.answers = graphics.NewAnswers(gfx.term.Tmux)

		return tea.Batch(
			tea.Raw(graphics.Probe(gfx.term)),
			tea.Tick(probeWait, func(time.Time) tea.Msg { return probeWaitMsg{} }),
		)
	}
}

// askCellSize asks the terminal its cell size again after a resize, as a change of font size
// makes, while covers draw as kitty graphics or sixel, whose pictures are as large as their
// cells.
//
// Parameters:
//   - msg: the message the model handled.
//
// Returns:
//   - tea.Cmd: the question, or nil.
func (m *Model) askCellSize(msg tea.Msg) tea.Cmd {
	if _, resized := msg.(tea.WindowSizeMsg); !resized || m.view.artwork == nil {
		return nil
	}

	if m.view.artwork.gfx.protocol == graphics.Blocks || m.view.artwork.gfx.protocol == 0 {
		return nil
	}

	return tea.Raw(graphics.CellQuery)
}

// Farewell returns the sequences that delete every kitty graphics image gofi uploaded, for the
// terminal to free their data as gofi quits. It returns "" when gofi uploaded none.
//
// Returns:
//   - string: the sequences.
func (m *Model) Farewell() string {
	if m.view.artwork == nil {
		return ""
	}

	return m.view.artwork.images.farewell(m.view.artwork.gfx.term)
}

// settleGraphics ends the probe and picks the protocol from what the terminal answered.
func (m *Model) settleGraphics() {
	m.view.artwork.gfx.settled = true
	m.pickGraphics()
}

// pickGraphics picks the protocol covers draw with from the setting and what the terminal
// answered, and logs a protocol that changes.
func (m *Model) pickGraphics() {
	gfx := &m.view.artwork.gfx

	next := graphics.Choose(gfx.mode, gfx.term, &gfx.answers)
	if next == gfx.protocol {
		return
	}

	gfx.protocol = next

	m.log.Info().
		Stringer("protocol", next).
		Stringer("mode", gfx.mode).
		Str("terminal", gfx.answers.Name).
		Bool("tmux", gfx.term.Tmux).
		Int("cell_width", gfx.answers.Cell.Width).
		Int("cell_height", gfx.answers.Cell.Height).
		Msg("cover art")
}
