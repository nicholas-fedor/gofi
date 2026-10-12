// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi/kitty"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/graphics"
)

// probeModel returns a model that logs to logged, under the given ui.cover_art mode.
//
// Parameters:
//   - t: the test.
//   - mode: the ui.cover_art value.
//   - logged: receives the model's log.
//
// Returns:
//   - *Model: the model, which has not had its environment yet.
func probeModel(t *testing.T, mode string, logged *strings.Builder) *Model {
	t.Helper()

	m, _ := newTestModel(t, "dark")
	m.log = zerolog.New(logged)
	m.view.artwork.gfx.mode = graphics.ParseMode(mode)

	return m
}

// sentProbe runs the command an environment or a setting returned and returns the probe it
// writes, without waiting out the probe's timer.
//
// Parameters:
//   - t: the test.
//   - cmd: the command, a batch of the probe and its wait.
//
// Returns:
//   - string: the probe.
func sentProbe(t *testing.T, cmd tea.Cmd) string {
	t.Helper()

	require.NotNil(t, cmd)

	batch, ok := cmd().(tea.BatchMsg)
	require.True(t, ok)
	require.Len(t, batch, 2, "the probe and its wait")

	raw, ok := batch[0]().(tea.RawMsg)
	require.True(t, ok)

	text, ok := raw.Msg.(string)
	require.True(t, ok)

	return text
}

// answer hands the model the answers a terminal gives the probe.
//
// Parameters:
//   - m: the model.
//   - msgs: the answers, in order.
func answer(m *Model, msgs ...tea.Msg) {
	for _, msg := range msgs {
		m.Update(msg)
	}
}

// kittyOK is the kitty graphics answer to the probe's query.
var kittyOK = uv.KittyGraphicsEvent{Options: kitty.Options{ID: graphics.ProbeID}, Payload: []byte("OK")}

// TestProbeKitty covers a probe kitty answers: the environment sends the probe, the answers
// pick kitty graphics once the attributes arrive, and the pick is logged with the terminal.
func TestProbeKitty(t *testing.T) {
	t.Parallel()

	var logged strings.Builder

	m := probeModel(t, "auto", &logged)

	_, cmd := m.Update(tea.EnvMsg{"TERM=xterm-kitty"})
	assert.Equal(t, graphics.Probe(graphics.Terminal{Tmux: false, Hidden: false}), sentProbe(t, cmd))
	assert.Zero(t, m.view.artwork.gfx.protocol, "no pick before the answers")

	answer(m, kittyOK, tea.TerminalVersionMsg{Name: "kitty(0.49.2)"}, uv.CellSizeEvent{Width: 9, Height: 20})
	assert.Zero(t, m.view.artwork.gfx.protocol, "no pick before the attributes")

	answer(m, uv.PrimaryDeviceAttributesEvent{62, 52, 0})
	assert.Equal(t, graphics.Kitty, m.view.artwork.gfx.protocol)
	assert.Contains(t, logged.String(), `"protocol":"kitty"`)
	assert.Contains(t, logged.String(), `"terminal":"kitty(0.49.2)"`)
	assert.Contains(t, logged.String(), `"cell_width":9`)

	m.Update(probeWaitMsg{})
	assert.Equal(t, graphics.Kitty, m.view.artwork.gfx.protocol, "the wait after the answers changes nothing")
}

// TestProbeInTmux covers the probe passing through tmux, which ends only on the attributes of
// the terminal tmux runs in, so sixel needs both tmux and Konsole to list it.
func TestProbeInTmux(t *testing.T) {
	t.Parallel()

	var logged strings.Builder

	m := probeModel(t, "auto", &logged)

	_, cmd := m.Update(tea.EnvMsg{"TMUX=/tmp/tmux-1000/default,1,0"})
	assert.Equal(t, graphics.Probe(graphics.Terminal{Tmux: true, Hidden: false}), sentProbe(t, cmd))

	answer(m, uv.CellSizeEvent{Width: 9, Height: 19}, uv.PrimaryDeviceAttributesEvent{1, 2, 4})
	assert.Zero(t, m.view.artwork.gfx.protocol, "tmux's own attributes")

	answer(m, tea.TerminalVersionMsg{Name: "Konsole 26.08.1"}, uv.PrimaryDeviceAttributesEvent{62, 1, 4})
	assert.Equal(t, graphics.Sixel, m.view.artwork.gfx.protocol)
	assert.Contains(t, logged.String(), `"tmux":true`)
}

// TestProbeTimesOut covers a terminal that never finishes answering, as one behind tmux with
// passthrough off: the wait ends the probe with blocks.
func TestProbeTimesOut(t *testing.T) {
	t.Parallel()

	var logged strings.Builder

	m := probeModel(t, "auto", &logged)

	m.Update(tea.EnvMsg{"TMUX=/tmp/tmux-1000/default,1,0"})
	answer(m, uv.PrimaryDeviceAttributesEvent{1, 2, 4})

	m.Update(probeWaitMsg{})
	assert.Equal(t, graphics.Blocks, m.view.artwork.gfx.protocol)
}

// TestProbeSkipped covers the terminal not being asked while ui.cover_art is blocks, nor inside
// zellij, where both pick blocks at once.
func TestProbeSkipped(t *testing.T) {
	t.Parallel()

	var logged strings.Builder

	blocks := probeModel(t, "blocks", &logged)
	_, cmd := blocks.Update(tea.EnvMsg{"TERM=xterm-kitty"})
	assert.Nil(t, cmd)
	assert.Equal(t, graphics.Blocks, blocks.view.artwork.gfx.protocol)

	zellij := probeModel(t, "auto", &logged)
	_, cmd = zellij.Update(tea.EnvMsg{"ZELLIJ=0"})
	assert.Nil(t, cmd)
	assert.Equal(t, graphics.Blocks, zellij.view.artwork.gfx.protocol)
}

// TestCoverArtSetting covers ui.cover_art changing while gofi runs: blocks then auto asks the
// terminal for the first time, a forced mode takes over from what it answered, and auto again
// picks from the same answers without asking twice. A change before the environment arrives
// waits for it.
func TestCoverArtSetting(t *testing.T) {
	t.Parallel()

	var logged strings.Builder

	m := probeModel(t, "blocks", &logged)

	_, cmd := m.Update(coverArtMsg{mode: "auto"})
	assert.Nil(t, cmd, "no environment yet")

	m.Update(coverArtMsg{mode: "blocks"})
	_, cmd = m.Update(tea.EnvMsg{"TERM=xterm-ghostty"})
	assert.Nil(t, cmd)
	assert.Equal(t, graphics.Blocks, m.view.artwork.gfx.protocol)

	_, cmd = m.Update(coverArtMsg{mode: "auto"})
	assert.Equal(t, graphics.Probe(graphics.Terminal{Tmux: false, Hidden: false}), sentProbe(t, cmd))

	answer(m, kittyOK, tea.TerminalVersionMsg{Name: "ghostty 1.3.1"}, uv.CellSizeEvent{Width: 10, Height: 20},
		uv.PrimaryDeviceAttributesEvent{62, 22, 52})
	assert.Equal(t, graphics.Kitty, m.view.artwork.gfx.protocol)

	_, cmd = m.Update(coverArtMsg{mode: "sixel"})
	assert.Nil(t, cmd)
	assert.Equal(t, graphics.Sixel, m.view.artwork.gfx.protocol)

	_, cmd = m.Update(coverArtMsg{mode: "auto"})
	assert.Nil(t, cmd, "asked once")
	assert.Equal(t, graphics.Kitty, m.view.artwork.gfx.protocol)
}

// TestCoverArtOption covers the model starting in the mode its options give.
func TestCoverArtOption(t *testing.T) {
	t.Parallel()

	m := NewModel(t.Context(), nil, &Options{CoverArt: "sixel", Log: zerolog.Nop()})
	assert.Equal(t, graphics.ForceSixel, m.view.artwork.gfx.mode)
}

// TestGraphicsMsgWithoutArtwork covers a model drawing no covers leaving the messages alone.
func TestGraphicsMsgWithoutArtwork(t *testing.T) {
	t.Parallel()

	m := &Model{}

	_, ok := m.graphicsMsg(tea.EnvMsg{})
	assert.False(t, ok)
}

// TestAskCellSize covers asking the cell size again: only after a resize, and only while covers
// draw as kitty graphics.
func TestAskCellSize(t *testing.T) {
	t.Parallel()

	var logged strings.Builder

	m := probeModel(t, "kitty", &logged)
	resize := tea.WindowSizeMsg{Width: 120, Height: 36}

	assert.Nil(t, m.askCellSize(resize), "no protocol yet")

	m.view.artwork.gfx.protocol = graphics.Kitty
	assert.Nil(t, m.askCellSize(tea.KeyPressMsg{}))

	raw, ok := m.askCellSize(resize)().(tea.RawMsg)
	require.True(t, ok)
	assert.Equal(t, graphics.CellQuery, raw.Msg)

	assert.Nil(t, (&Model{}).askCellSize(resize), "no covers")
	assert.Empty(t, (&Model{}).Farewell())
}

// TestRefusedImage covers the terminal refusing an upload: the answer is logged for the image.
func TestRefusedImage(t *testing.T) {
	t.Parallel()

	var logged strings.Builder

	m := probeModel(t, "kitty", &logged)
	m.log = m.log.Level(zerolog.DebugLevel)

	m.Update(uv.KittyGraphicsEvent{Options: kitty.Options{ID: 7}, Payload: []byte("ENODATA:no data")})
	assert.Contains(t, logged.String(), "kitty graphics refused an image")
	assert.Contains(t, logged.String(), `"image":7`)
	assert.False(t, m.view.artwork.gfx.answers.Kitty, "an upload's answer is not the probe's")
}
