// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artwork

import (
	"fmt"
	"io"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/render"
)

// probeArt returns covers that log to a builder, under a ui.cover_art mode.
//
// Parameters:
//   - t: the test.
//   - mode: the ui.cover_art value.
//   - logged: receives the covers' log.
//
// Returns:
//   - *Artwork: the covers, which have not had their environment yet.
func probeArt(t *testing.T, mode string, logged *strings.Builder) *Artwork {
	t.Helper()

	logger := zerolog.New(logged)

	return New(t.Context(), nil, mode, &logger)
}

// assertProbes checks that the command an environment or a setting returned starts the program's check
// of how the terminal draws images.
//
// Parameters:
//   - t: the test.
//   - cmd: the command.
func assertProbes(t *testing.T, cmd tea.Cmd) {
	t.Helper()

	require.NotNil(t, cmd)
	assert.Equal(t, tea.RequestImageSupport(), cmd())
}

// answer delivers a terminal's replies to the probe to the covers.
//
// Parameters:
//   - t: the test.
//   - a: the covers.
//   - msgs: the answers, in order.
func answer(t *testing.T, a *Artwork, msgs ...tea.Msg) {
	t.Helper()

	for _, msg := range msgs {
		_, ok := a.probe(msg)
		require.True(t, ok, "%T is an answer", msg)
	}
}

// kittyOK is the kitty graphics answer to the probe's query.
var kittyOK = uv.KittyGraphicsEvent{Payload: []byte("OK")}

// TestProbeKitty covers a probe kitty answers. The environment sends the probe, whose answers pick
// kitty graphics once the program ends it. The pick is logged with the terminal.
func TestProbeKitty(t *testing.T) {
	t.Parallel()

	var logged strings.Builder

	m := probeArt(t, "auto", &logged)

	cmd, _ := m.probe(tea.EnvMsg{"TERM=xterm-kitty"})
	assertProbes(t, cmd)
	assert.Zero(t, m.gfx.protocol, "no pick before the answers")

	answer(t, m, kittyOK, tea.TerminalVersionMsg{Name: "kitty(0.49.2)"}, uv.CellSizeEvent{Width: 9, Height: 20},
		uv.PrimaryDeviceAttributesEvent{62, 52, 0})
	assert.Zero(t, m.gfx.protocol, "no pick before the end of the probe")

	answer(t, m, tea.ImageSupportMsg{})
	assert.Equal(t, graphics.Kitty, m.gfx.protocol)
	assert.Contains(t, logged.String(), `"protocol":"kitty"`)
	assert.Contains(t, logged.String(), `"terminal":"kitty(0.49.2)"`)
	assert.Contains(t, logged.String(), `"cell_width":9`)
}

// TestProbeInTmux covers the probe passing through tmux, where the covers draw as sixel once Bubble Tea
// picks it. A stray attributes answer of tmux's own does not pick it.
func TestProbeInTmux(t *testing.T) {
	t.Parallel()

	var logged strings.Builder

	m := probeArt(t, "auto", &logged)

	cmd, _ := m.probe(tea.EnvMsg{"TMUX=/tmp/tmux-1000/default,1,0"})
	assertProbes(t, cmd)

	answer(t, m, uv.CellSizeEvent{Width: 9, Height: 19}, uv.PrimaryDeviceAttributesEvent{1, 2, 4},
		tea.ImageSupportMsg{}, uv.PrimaryDeviceAttributesEvent{1, 2, 4})
	assert.Equal(t, graphics.Blocks, m.gfx.protocol)

	answer(t, m, tea.ImageSupportMsg{Protocol: tea.ImageProtocolSixel})
	assert.Equal(t, graphics.Sixel, m.gfx.protocol)
	assert.Contains(t, logged.String(), `"tmux":true`)
}

// TestProbeCut covers a probe that ends before the terminal has answered, such as over a slow
// connection. The covers draw in blocks until the late answers arrive, which need no second end of the
// probe to count.
func TestProbeCut(t *testing.T) {
	t.Parallel()

	cell := uv.CellSizeEvent{Width: 9, Height: 19}
	tmux := tea.EnvMsg{"TMUX=/tmp/tmux-1000/default,1,0"}

	for _, tt := range []struct {
		name  string
		env   tea.EnvMsg
		early []tea.Msg
		late  []tea.Msg
		want  graphics.Protocol
	}{
		{
			name: "kitty", env: tea.EnvMsg{"TERM=xterm-kitty"}, early: nil,
			late: []tea.Msg{kittyOK, tea.TerminalVersionMsg{Name: "kitty(0.49.2)"}}, want: graphics.Kitty,
		},
		{
			name: "sixel", env: tea.EnvMsg{"TERM=foot"}, early: nil,
			late: []tea.Msg{cell, uv.PrimaryDeviceAttributesEvent{62, 4}}, want: graphics.Sixel,
		},
		{
			name: "ghostty in tmux", env: tmux, early: []tea.Msg{cell, uv.PrimaryDeviceAttributesEvent{1, 2, 4}},
			late: []tea.Msg{kittyOK, tea.TerminalVersionMsg{Name: "ghostty 1.3.1"}}, want: graphics.Kitty,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var logged strings.Builder

			m := probeArt(t, "auto", &logged)

			_, _ = m.probe(tt.env)
			answer(t, m, tt.early...)
			answer(t, m, tea.ImageSupportMsg{})
			assert.Equal(t, graphics.Blocks, m.gfx.protocol)

			answer(t, m, tt.late...)
			assert.Equal(t, tt.want, m.gfx.protocol)
		})
	}
}

// TestProbeForwarded covers a terminal behind Windows, which answers the attributes itself and passes the
// terminal's own answers on once the probe has ended. The covers stay in blocks.
func TestProbeForwarded(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"kitty(0.49.2)", "ghostty 1.3.1", "iTerm2 3.7.10"} {
		var logged strings.Builder

		m := probeArt(t, "auto", &logged)

		_, _ = m.probe(tea.EnvMsg{"TERM=xterm-256color"})
		answer(t, m, uv.PrimaryDeviceAttributesEvent{61, 6, 7}, tea.ImageSupportMsg{}, kittyOK,
			tea.TerminalVersionMsg{Name: name})
		assert.Equal(t, graphics.Blocks, m.gfx.protocol, name)
	}
}

// TestProbeSkipped covers the terminal not being asked while ui.cover_art is blocks. zellij is not
// asked either, and both pick blocks at once.
func TestProbeSkipped(t *testing.T) {
	t.Parallel()

	var logged strings.Builder

	blocks := probeArt(t, "blocks", &logged)
	cmd, _ := blocks.probe(tea.EnvMsg{"TERM=xterm-kitty"})
	assert.Nil(t, cmd)
	assert.Equal(t, graphics.Blocks, blocks.gfx.protocol)

	zellij := probeArt(t, "auto", &logged)
	cmd, _ = zellij.probe(tea.EnvMsg{"ZELLIJ=0"})
	assert.Nil(t, cmd)
	assert.Equal(t, graphics.Blocks, zellij.gfx.protocol)
}

// TestUseMode covers ui.cover_art changing while gofi runs:
//   - blocks then auto asks the terminal for the first time.
//   - a forced mode takes over from what it answered.
//   - auto again picks from the same answers without asking twice.
//   - a change before the environment arrives waits for it.
func TestUseMode(t *testing.T) {
	t.Parallel()

	var logged strings.Builder

	m := probeArt(t, "blocks", &logged)

	cmd := m.useMode("auto")
	assert.Nil(t, cmd, "no environment yet")

	assert.Nil(t, m.useMode("blocks"))
	cmd, _ = m.probe(tea.EnvMsg{"TERM=xterm-ghostty"})
	assert.Nil(t, cmd)
	assert.Equal(t, graphics.Blocks, m.gfx.protocol)

	cmd = m.useMode("auto")
	assertProbes(t, cmd)

	answer(t, m, kittyOK, tea.TerminalVersionMsg{Name: "ghostty 1.3.1"}, uv.CellSizeEvent{Width: 10, Height: 20},
		uv.PrimaryDeviceAttributesEvent{62, 22, 52}, tea.ImageSupportMsg{})
	assert.Equal(t, graphics.Kitty, m.gfx.protocol)

	cmd = m.useMode("sixel")
	assert.Nil(t, cmd)
	assert.Equal(t, graphics.Sixel, m.gfx.protocol)

	cmd = m.useMode("auto")
	assert.Nil(t, cmd, "asked once")
	assert.Equal(t, graphics.Kitty, m.gfx.protocol)
}

// TestNewMode covers the covers starting in the mode they are given.
func TestNewMode(t *testing.T) {
	t.Parallel()

	var logged strings.Builder

	assert.Equal(t, graphics.ParseMode("sixel"), probeArt(t, "sixel", &logged).gfx.mode)
}

// TestUsesCellSize covers the covers using the cell size only while they draw as kitty graphics or
// sixel.
func TestUsesCellSize(t *testing.T) {
	t.Parallel()

	var logged strings.Builder

	a := probeArt(t, "kitty", &logged)

	assert.False(t, a.UsesCellSize(), "no protocol yet")

	a.gfx.protocol = graphics.Blocks
	assert.False(t, a.UsesCellSize(), "blocks")

	a.gfx.protocol = graphics.Kitty
	assert.True(t, a.UsesCellSize())
}

// TestProbeOtherMessages covers messages that are not the probe's being left to the rest of the
// TUI, and the protocol of no covers.
func TestProbeOtherMessages(t *testing.T) {
	t.Parallel()

	var (
		logged strings.Builder
		none   *Artwork
	)

	_, ok := probeArt(t, "auto", &logged).probe(tea.WindowSizeMsg{Width: 80, Height: 24})
	assert.False(t, ok)
	assert.Zero(t, none.Protocol())
	assert.False(t, none.Probed())
}

// TestRefusedImage covers the terminal refusing an upload, whose answer is logged for the image. A late
// error for the probe's own query is not logged.
func TestRefusedImage(t *testing.T) {
	t.Parallel()

	var logged strings.Builder

	logger := zerolog.New(&logged).Level(zerolog.DebugLevel)
	a := New(t.Context(), nil, "kitty", &logger)

	id := int(a.images.take(render.TrueColor))

	answer(t, a, tea.ImageSupportMsg{},
		uv.KittyGraphicsEvent{Options: kitty.Options{ID: 7577}, Payload: []byte("EINVAL:bad")})
	assert.NotContains(t, logged.String(), "refused", "a late answer to the probe")

	answer(t, a, uv.KittyGraphicsEvent{Options: kitty.Options{ID: id}, Payload: []byte("ENODATA:no data")})
	assert.Contains(t, logged.String(), "kitty graphics refused an image")
	assert.Contains(t, logged.String(), fmt.Sprintf(`"image":%d`, id))
}

// probedModel is a program's model that hands every message to the covers and quits once the probe
// ends.
type probedModel struct{ art *Artwork }

// Init asks nothing, since the program's environment starts the probe.
//
// Returns:
//   - tea.Cmd: nil.
func (probedModel) Init() tea.Cmd { return nil }

// Update hands the message to the covers.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Model: the model.
//   - tea.Cmd: the covers' command, or a quit once the probe has ended.
func (m probedModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd, _ := m.art.probe(msg)
	if m.art.Probed() {
		return m, tea.Quit
	}

	return m, cmd
}

// View draws an empty frame.
//
// Returns:
//   - tea.View: the frame.
func (probedModel) View() tea.View { return tea.NewView("") }

// scriptedTerminal is a terminal that types its answers after the request for its attributes.
type scriptedTerminal struct {
	// typed takes the answers.
	typed io.Writer
	// answers are the answers, until they are typed.
	answers string
}

// Write takes what the program writes.
//
// Parameters:
//   - p: the bytes.
//
// Returns:
//   - int: the number of bytes.
//   - error: nil.
func (s *scriptedTerminal) Write(p []byte) (int, error) {
	if s.answers != "" && strings.Contains(string(p), ansi.RequestPrimaryDeviceAttributes) {
		go func(answers string) { _, _ = io.WriteString(s.typed, answers) }(s.answers)

		s.answers = ""
	}

	return len(p), nil
}

// TestProbeProgram covers the probe in a running program. Bubble Tea sends the questions and reads the
// answers, and the covers get each answer as a message.
func TestProbeProgram(t *testing.T) {
	t.Parallel()

	const cell, took = "\x1b[6;20;10t", "\x1b_Gi=7577;OK\x1b\\"

	for _, tt := range []struct {
		name    string
		env     string
		answers string
		want    graphics.Protocol
	}{
		{
			name: "kitty", env: "TERM=xterm-kitty",
			answers: took + "\x1bP>|kitty(0.49.2)\x1b\\" + cell + "\x1b[?62;52c", want: graphics.Kitty,
		},
		{name: "foot", env: "TERM=foot", answers: cell + "\x1b[?62;4c", want: graphics.Sixel},
		{
			name: "konsole in tmux", env: "TMUX=/nonexistent,1,0",
			answers: "\x1bP>|Konsole 26.08.1\x1b\\" + cell + "\x1b[?1;2;4c\x1b[?62;1;4c", want: graphics.Sixel,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var logged strings.Builder

			in, typed := io.Pipe()
			t.Cleanup(func() { assert.NoError(t, typed.Close()) })

			art := probeArt(t, "auto", &logged)

			_, err := tea.NewProgram(probedModel{art: art}, tea.WithContext(t.Context()), tea.WithInput(in),
				tea.WithOutput(&scriptedTerminal{typed: typed, answers: tt.answers}),
				tea.WithEnvironment([]string{tt.env})).Run()
			require.NoError(t, err)
			assert.Equal(t, tt.want, art.Protocol())
		})
	}
}
