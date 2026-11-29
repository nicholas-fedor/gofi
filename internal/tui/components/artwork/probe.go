// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artwork

import (
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
)

// coverGraphics holds how the terminal draws covers. It keeps the ui.cover_art setting and where
// gofi runs. It keeps what the terminal answered the probe and the protocol they pick.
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

// askCellSize asks the terminal its cell size again, as after a resize. A change of font size
// makes a resize. It asks only while covers draw as kitty graphics or sixel, whose pictures are
// as large as their cells.
//
// Returns:
//   - tea.Cmd: the question, or nil while covers draw as blocks or before the probe settles.
func (a *Artwork) askCellSize() tea.Cmd {
	if a.gfx.protocol == graphics.Blocks || a.gfx.protocol == 0 {
		return nil
	}

	return tea.Raw(graphics.CellQuery)
}

// probe handles the messages that find how the terminal draws covers. The program's environment
// starts the probe. The terminal's answers and the end of the wait for them follow.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the probe and its wait, or nil.
//   - bool: whether the message was one of them.
func (a *Artwork) probe(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.EnvMsg:
		a.gfx.term, a.gfx.env = graphics.TerminalOf(msg.Getenv), true

		return a.ask(), true
	case probeWaitMsg:
		if !a.gfx.settled {
			a.settle()
		}

		return nil, true
	default:
		return nil, a.answer(msg)
	}
}

// Protocol returns the protocol covers draw with.
//
// Returns:
//   - graphics.Protocol: the protocol, or 0 until the probe settles and for a nil Artwork.
func (a *Artwork) Protocol() graphics.Protocol {
	if a == nil {
		return 0
	}

	return a.gfx.protocol
}

// useMode takes the ui.cover_art setting after a change of the settings, such as through the
// Settings view or gofi config set. It picks the protocol again, and probes the terminal first
// when the setting calls for it.
//
// Parameters:
//   - mode: the ui.cover_art value.
//
// Returns:
//   - tea.Cmd: the probe and its wait, or nil.
func (a *Artwork) useMode(mode string) tea.Cmd {
	a.gfx.mode = graphics.ParseMode(mode)

	return a.ask()
}

// answer takes in one of the terminal's answers to the probe. The primary device attributes
// that end the probe settle it.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - bool: whether the message was an answer.
func (a *Artwork) answer(msg tea.Msg) bool {
	answers := &a.gfx.answers

	switch msg := msg.(type) {
	case uv.KittyGraphicsEvent:
		answers.Graphics(msg.Options.ID, string(msg.Payload))

		if msg.Options.ID != graphics.ProbeID {
			a.log.Debug().Int("image", msg.Options.ID).Bytes("answer", msg.Payload).
				Msg("kitty graphics refused an image")
		}
	case tea.TerminalVersionMsg:
		answers.Version(msg.Name)
	case uv.CellSizeEvent:
		answers.CellSize(msg.Width, msg.Height)
	case uv.PrimaryDeviceAttributesEvent:
		if answers.Attributes(msg) {
			a.settle()
		}
	default:
		return false
	}

	return true
}

// ask sends the probe the first time the setting and the environment call for it, and otherwise
// picks the protocol again from what is known. A terminal is not asked while covers draw as
// blocks, nor inside a multiplexer the probe cannot see through.
//
// Returns:
//   - tea.Cmd: the probe and its wait, or nil.
func (a *Artwork) ask() tea.Cmd {
	gfx := &a.gfx

	switch {
	case !gfx.env:
		return nil
	case gfx.asked:
		if gfx.settled {
			a.pick()
		}

		return nil
	case gfx.mode == graphics.ForceBlocks, gfx.term.Hidden:
		a.settle()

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

// settle ends the probe and picks the protocol from what the terminal answered.
func (a *Artwork) settle() {
	a.gfx.settled = true
	a.pick()
}

// pick picks the protocol covers draw with from the setting and what the terminal answered, and
// logs a protocol that changes.
func (a *Artwork) pick() {
	gfx := &a.gfx

	next := graphics.Choose(gfx.mode, gfx.term, &gfx.answers)
	if next == gfx.protocol {
		return
	}

	gfx.protocol = next

	a.log.Info().
		Stringer("protocol", next).
		Stringer("mode", gfx.mode).
		Str("terminal", gfx.answers.Name).
		Bool("tmux", gfx.term.Tmux).
		Int("cell_width", gfx.answers.Cell.Width).
		Int("cell_height", gfx.answers.Cell.Height).
		Msg("cover art")
}
