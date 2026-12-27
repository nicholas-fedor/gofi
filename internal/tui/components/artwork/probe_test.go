// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artwork

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi/kitty"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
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

// sentProbe runs the command an environment or a setting returned and returns the probe it writes,
// without waiting out the probe's timer.
//
// Parameters:
//   - t: the test.
//   - cmd: the command. That is a batch of the probe and its wait.
//
// Returns:
//   - string: the probe.
func sentProbe(t *testing.T, cmd tea.Cmd) string {
	t.Helper()

	require.NotNil(t, cmd)

	batch, ok := cmd().(tea.BatchMsg)
	require.True(t, ok)
	require.Len(t, batch, 2, "the probe and its wait")

	for _, msg := range designtest.RunCmds(batch[0]) {
		if raw, asked := msg.(tea.RawMsg); asked {
			return fmt.Sprint(raw.Msg)
		}
	}

	require.Fail(t, "the covers send no probe")

	return ""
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
var kittyOK = uv.KittyGraphicsEvent{Options: kitty.Options{ID: graphics.ProbeID}, Payload: []byte("OK")}

// TestProbeKitty covers a probe kitty answers. The environment sends the probe, whose answers pick
// kitty graphics once the attributes arrive. The pick is logged with the terminal.
func TestProbeKitty(t *testing.T) {
	t.Parallel()

	var logged strings.Builder

	m := probeArt(t, "auto", &logged)

	cmd, _ := m.probe(tea.EnvMsg{"TERM=xterm-kitty"})
	assert.Equal(t, graphics.Probe(graphics.Terminal{Tmux: false, Hidden: false}), sentProbe(t, cmd))
	assert.Zero(t, m.gfx.protocol, "no pick before the answers")

	answer(t, m, kittyOK, tea.TerminalVersionMsg{Name: "kitty(0.49.2)"}, uv.CellSizeEvent{Width: 9, Height: 20})
	assert.Zero(t, m.gfx.protocol, "no pick before the attributes")

	answer(t, m, uv.PrimaryDeviceAttributesEvent{62, 52, 0})
	assert.Equal(t, graphics.Kitty, m.gfx.protocol)
	assert.Contains(t, logged.String(), `"protocol":"kitty"`)
	assert.Contains(t, logged.String(), `"terminal":"kitty(0.49.2)"`)
	assert.Contains(t, logged.String(), `"cell_width":9`)

	_, _ = m.probe(probeWaitMsg{})
	assert.Equal(t, graphics.Kitty, m.gfx.protocol, "the wait after the answers changes nothing")
}

// TestProbeInTmux covers the probe passing through tmux. The probe ends only on the attributes of
// the terminal tmux runs in, so sixel needs both tmux and Konsole to list it.
func TestProbeInTmux(t *testing.T) {
	t.Parallel()

	var logged strings.Builder

	m := probeArt(t, "auto", &logged)

	cmd, _ := m.probe(tea.EnvMsg{"TMUX=/tmp/tmux-1000/default,1,0"})
	assert.Equal(t, graphics.Probe(graphics.Terminal{Tmux: true, Hidden: false}), sentProbe(t, cmd))

	answer(t, m, uv.CellSizeEvent{Width: 9, Height: 19}, uv.PrimaryDeviceAttributesEvent{1, 2, 4})
	assert.Zero(t, m.gfx.protocol, "tmux's own attributes")

	answer(t, m, tea.TerminalVersionMsg{Name: "Konsole 26.08.1"}, uv.PrimaryDeviceAttributesEvent{62, 1, 4})
	assert.Equal(t, graphics.Sixel, m.gfx.protocol)
	assert.Contains(t, logged.String(), `"tmux":true`)
}

// TestProbeTimesOut covers a terminal that never finishes answering.
func TestProbeTimesOut(t *testing.T) {
	t.Parallel()

	var logged strings.Builder

	m := probeArt(t, "auto", &logged)

	_, _ = m.probe(tea.EnvMsg{"TMUX=/tmp/tmux-1000/default,1,0"})
	answer(t, m, uv.PrimaryDeviceAttributesEvent{1, 2, 4})

	_, _ = m.probe(probeWaitMsg{})
	assert.Equal(t, graphics.Blocks, m.gfx.protocol)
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
	assert.Equal(t, graphics.Probe(graphics.Terminal{Tmux: false, Hidden: false}), sentProbe(t, cmd))

	answer(t, m, kittyOK, tea.TerminalVersionMsg{Name: "ghostty 1.3.1"}, uv.CellSizeEvent{Width: 10, Height: 20},
		uv.PrimaryDeviceAttributesEvent{62, 22, 52})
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
}

// TestRefusedImage covers the terminal refusing an upload, whose answer is logged for the image.
func TestRefusedImage(t *testing.T) {
	t.Parallel()

	var logged strings.Builder

	logger := zerolog.New(&logged).Level(zerolog.DebugLevel)
	a := New(t.Context(), nil, "kitty", &logger)

	_, ok := a.probe(uv.KittyGraphicsEvent{Options: kitty.Options{ID: 7}, Payload: []byte("ENODATA:no data")})
	require.True(t, ok)
	assert.Contains(t, logged.String(), "kitty graphics refused an image")
	assert.Contains(t, logged.String(), `"image":7`)
	assert.False(t, a.gfx.answers.Kitty, "an upload's answer is not the probe's")
}
