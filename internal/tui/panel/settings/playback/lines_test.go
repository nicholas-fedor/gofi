// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
	settingstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
)

// TestPlaybackLines covers the Playback section.
//
// The sample rate's picker names the rate the setting holds and opens its menu. The output shows as
// the Now playing view names it, and is left out for a device not known. ReplayGain's mode,
// steppers and clip limit follow, with the gains' ranges from their settings.
func TestPlaybackLines(t *testing.T) {
	t.Parallel()

	state := New(settingstest.NewHost(), settingstest.BoardOutput())
	lines := state.Lines("Playback")

	assert.Equal(t, []string{sampleRateCopy, caption.GainLabel, preampCopy, clipCopy, fallbackGainCopy},
		settingstest.Labels(lines))
	assert.Equal(t, "Auto", lines[2].Value.Text)
	assert.Equal(t, pane.ValuePicker, lines[2].Value.Kind)
	assert.Equal(t, len("Auto")+pane.PickerPad, lines[2].Value.Width)
	assert.Equal(t, pane.ActMenu, lines[2].Act.Kind)
	assert.Equal(t, settings.SampleRateKey, lines[2].Act.Key)
	assert.Equal(t, "44.1 kHz · float32", lines[5].Value.Text)

	state.SetOutput(output.Device{Backend: "PipeWire", Format: "float32", SampleRate: 192_000})
	assert.Equal(t, "PipeWire · 192 kHz · float32", state.Lines("Playback")[5].Value.Text, "the rate in use now")
	assert.Equal(t, 2, lines[10].Value.Chosen, "album")
	assert.Equal(t, "−6.0 dB", lines[19].Value.Text)
	assert.Equal(t, "For tracks without ReplayGain data, from −15 to +15 dB.", lines[20].Label)

	state.SetOutput(output.Device{Backend: "", Format: "", SampleRate: 0})
	assert.Equal(t, "PipeWire · 192 kHz · float32", state.Lines("Playback")[5].Value.Text,
		"an output that reports no rate leaves the one named")

	unknown := New(settingstest.NewHost(), output.Device{Backend: "", Format: "", SampleRate: 0})
	assert.Equal(t, pane.ValueNone, unknown.Lines("Playback")[5].Value.Kind, "no device names no output")
}

// TestRateMenu covers the Sample rate menu, with Auto and each rate the setting offers.
//
// It is as wide as the longest, with the cursor on the rate held.
//
// The picker carries the menu while it is open.
func TestRateMenu(t *testing.T) {
	t.Parallel()

	host := settingstest.NewHost()
	state := New(host, settingstest.BoardOutput())

	menu := state.rateMenu()
	assert.Equal(t, 0, menu.Cursor, "the cursor starts on Auto")
	assert.Equal(t, pane.MenuInset+len("176.4 kHz"), menu.Width, "the menu fits its longest rate")
	assert.Len(t, menu.Rows, 7)
	assert.Nil(t, menu.Edit)

	host.Write(settings.SampleRateKey, "96000")
	assert.Equal(t, 4, state.rateMenu().Cursor)

	host.Menu = state.rateMenu()
	assert.Same(t, host.Menu, state.Lines("Playback")[2].Value.Menu)
	assert.Equal(t, autoRateCopy, rateLabel("auto"))
}

// TestSigned covers the ends of a range: below zero with the minus sign, above it with a plus,
// and zero bare.
func TestSigned(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "−15", signed(-15))
	assert.Equal(t, "+15", signed(15))
	assert.Equal(t, "0", signed(0))
	assert.Equal(t, "+2", signed(1.6), "a whole number")
}
