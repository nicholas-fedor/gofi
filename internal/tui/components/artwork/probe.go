// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artwork

import (
	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
)

// coverGraphics holds how the terminal draws covers, from the ui.cover_art setting and where gofi
// runs. It keeps what the terminal answered the probe and the protocol they pick.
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
	// settled reports the probe ended or was not needed. An answer that comes after a timeout still counts.
	settled bool
}

// newCoverGraphics returns the cover graphics of a TUI before anything of its terminal is known,
// under the auto mode.
//
// Returns:
//   - coverGraphics: the cover graphics.
func newCoverGraphics() coverGraphics {
	return coverGraphics{
		answers: graphics.Answers{
			Name: "", Cell: graphics.Size{Width: 0, Height: 0}, Kitty: false, Sixel: false, PickedSixel: false,
		},
		term: graphics.Terminal{Tmux: false, Hidden: false},
		mode: graphics.Auto, protocol: 0, env: false, asked: false, settled: false,
	}
}

// probe handles the messages that find how the terminal draws covers. Those are the program's
// environment, which starts the probe, the terminal's answers, and the end of the probe.
//
// Bubble Tea sends the probe and ends it once every answer is in, or after about a second. gofi
// draws the covers itself and picks their protocol from the same answers. It takes only whether sixel
// works inside tmux from Bubble Tea's pick.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the probe, or nil.
//   - bool: whether the message was one of them.
func (a *Artwork) probe(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.EnvMsg:
		a.gfx.term, a.gfx.env = graphics.TerminalOf(msg.Getenv), true

		return a.ask(), true
	case tea.ImageSupportMsg:
		a.gfx.answers.PickedSixel = msg.Protocol == tea.ImageProtocolSixel
		a.settle()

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

// Probed reports whether the probe was sent and has ended. From then on Bubble Tea asks the terminal
// its cell size again on every resize.
//
// Returns:
//   - bool: whether it has, false for a nil Artwork.
func (a *Artwork) Probed() bool {
	return a != nil && a.gfx.asked && a.gfx.settled
}

// useMode takes the ui.cover_art setting after a change of the settings, such as through the
// Settings view or gofi config set. It picks the protocol again, and probes the terminal first when
// the setting calls for it.
//
// Parameters:
//   - mode: the ui.cover_art value.
//
// Returns:
//   - tea.Cmd: the probe, or nil.
func (a *Artwork) useMode(mode string) tea.Cmd {
	a.gfx.mode = graphics.ParseMode(mode)

	return a.ask()
}

// answer takes in one of the terminal's answers to the probe. An answer about an image gofi uploaded is
// the terminal refusing it, which is logged.
//
// An answer that comes once the probe has settled, such as over a slow connection, picks the protocol
// again. Bubble Tea sends its message again only when its own pick changes. Outside tmux, the attributes
// are the last answer.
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
		answers.Graphics(string(msg.Payload))

		//nolint:gosec // An ID past 32 bits is not gofi's, and wrapping it only affects a debug log.
		if a.images.live[graphics.ID(msg.Options.ID)] {
			a.log.Debug().Int("image", msg.Options.ID).Bytes("answer", msg.Payload).
				Msg("kitty graphics refused an image")
		}
	case tea.TerminalVersionMsg:
		answers.Version(msg.Name)
	case uv.CellSizeEvent:
		answers.CellSize(msg.Width, msg.Height)
	case uv.PrimaryDeviceAttributesEvent:
		answers.Attributes(msg)

		// Inside tmux, the terminal it runs in can still answer after tmux has.
		if a.gfx.asked && !a.gfx.term.Tmux {
			answers.Complete()
		}
	default:
		return false
	}

	a.pick()

	return true
}

// ask sends the probe the first time the setting and the environment call for it, and otherwise
// picks the protocol again from what is known.
//
// A terminal is not asked while covers draw as blocks. A multiplexer the probe cannot see through
// is not asked either.
//
// Returns:
//   - tea.Cmd: the probe, or nil.
func (a *Artwork) ask() tea.Cmd {
	gfx := &a.gfx

	switch {
	case !gfx.env:
		return nil
	case gfx.asked:
		a.pick()

		return nil
	case gfx.mode == graphics.ForceBlocks, gfx.term.Hidden:
		a.settle()

		return nil
	default:
		gfx.asked, gfx.settled = true, false

		return tea.RequestImageSupport
	}
}

// settle ends the probe and picks the protocol from what the terminal answered so far.
func (a *Artwork) settle() {
	a.gfx.settled = true
	a.pick()
}

// pick picks the protocol covers draw with from the setting and what the terminal answered, and
// logs a protocol that changes. It picks nothing while the probe runs.
func (a *Artwork) pick() {
	gfx := &a.gfx

	if !gfx.settled {
		return
	}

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
