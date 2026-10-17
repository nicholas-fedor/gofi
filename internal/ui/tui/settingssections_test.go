// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/doctor"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/nowplaying"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// labels returns the labels of the lines the cursor stops on, top down.
func labels(lines []paneLine) []string {
	out := make([]string, 0, len(lines))
	for _, at := range paneStops(lines) {
		out = append(out, lines[at].label)
	}

	return out
}

// TestPlaybackLines covers the Playback section: the sample rates the setting offers, the
// output the Now playing view names, left out for a device not known, and ReplayGain's mode,
// steppers and clip limit, with the gains' ranges from their settings.
func TestPlaybackLines(t *testing.T) {
	t.Parallel()

	state := settingsBoardState(t, "settings-playback-120x36")
	lines := state.playbackLines()

	assert.Equal(t, []string{sampleRateCopy, nowplaying.GainLabel, preampCopy, clipCopy, fallbackGainCopy}, labels(lines))
	assert.Equal(t, []string{"44.1 kHz", "48 kHz", "96 kHz"}, lines[2].value.pills)
	assert.Equal(t, []string{"44100", "48000", "96000"}, lines[2].act.choices)
	assert.Equal(t, "44.1 kHz · float32", lines[5].value.text)
	assert.Equal(t, 2, lines[10].value.chosen, "album")
	assert.Equal(t, "−6.0 dB", lines[19].value.text)
	assert.Equal(t, "For tracks without ReplayGain data, from −15 to +15 dB.", lines[20].label)

	state.live.output = audio.Device{Backend: "", Format: "", SampleRate: 0}
	assert.Equal(t, valueNone, state.playbackLines()[5].value.kind, "no device names no output")
}

// TestNotifyLines covers the Notifications section and its Desktop row: nothing before the check
// runs, checking while it runs, and the check's detail, warning or failure once it ran.
func TestNotifyLines(t *testing.T) {
	t.Parallel()

	state := settingsBoardState(t, "settings-notifications-120x36")
	assert.Equal(t, []string{trackChangesCopy}, labels(state.notifyLines()))

	// tests lists desktop checks and the value the Desktop row shows.
	tests := []struct {
		name  string
		check desktopCheck
		want  paneValue
	}{
		{"not asked", desktopCheck{check: doctor.Check{}, asked: false, done: false}, noValue()},
		{
			"running",
			desktopCheck{check: doctor.Check{}, asked: true, done: false},
			textValue(style.GlyphLoading, theme.Accent, checkingCopy, theme.TextMuted),
		},
		{
			"warning",
			desktopCheck{check: doctor.Check{Warn: "no service"}, asked: true, done: true},
			textValue(style.GlyphSignIn, theme.Warning, "no service", theme.TextMuted),
		},
		{
			"failed",
			desktopCheck{check: doctor.Check{Err: errors.New("broken")}, asked: true, done: true},
			textValue(style.GlyphFailed, theme.Error, "broken", theme.TextMuted),
		},
		{
			"passed",
			desktopCheck{check: doctor.Check{Detail: "fine"}, asked: true, done: true},
			textValue(style.GlyphDone, theme.Success, "fine", theme.TextMuted),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			state := settingsBoardState(t, "settings-notifications-120x36")
			state.desktop = tt.check

			assert.Equal(t, tt.want, state.desktopValue())
		})
	}
}

// TestCheckDesktop covers the desktop check running once, and not at all with nothing to check
// with.
func TestCheckDesktop(t *testing.T) {
	t.Parallel()

	state := settingsBoardState(t, "settings-notifications-120x36")
	state.desktop = desktopCheck{check: doctor.Check{}, asked: false, done: false}
	assert.Nil(t, state.checkDesktop(), "no probe checks nothing")
	assert.False(t, state.desktop.asked)

	state.live.probe = func(ctx context.Context) (string, error) { return "", errors.New("no bus") }

	checked, ok := state.checkDesktop()().(desktopCheckedMsg)
	require.True(t, ok)
	assert.NotEmpty(t, checked.check.Warn)
	assert.Nil(t, state.checkDesktop(), "the check runs once")
}

// TestAdvancedLines covers the Advanced section: the mouse, how covers draw, the welcome's
// button, which asks the model to show the first run again, where credentials are kept, the
// directories from the home directory and the log level.
func TestAdvancedLines(t *testing.T) {
	t.Parallel()

	state := settingsBoardState(t, "settings-advanced-120x36")
	lines := state.advancedLines()

	assert.Equal(t, []string{mouseCopy, coverArtCopy, welcomeCrumb}, labels(lines))
	assert.Equal(t, []string{"Auto", "Kitty", "Sixel", "Blocks"}, lines[5].value.pills)
	assert.Equal(t, coverArtKey, lines[5].act.key)
	assert.Equal(t, []string{"auto", "kitty", "sixel", "blocks"}, lines[5].act.choices)
	assert.Equal(t, sourcesview.BackendName(secrets.BackendKeyring), lines[8].value.text)
	assert.Equal(t, "~/.config/gofi", lines[17].value.text)
	assert.Equal(t, "info", lines[21].value.text)
	assert.Equal(t, settingsActionMsg{arg: "", act: actionWelcome}, lines[11].act.press(0)())

	file := state.values[secretsBackendKey]
	file.Text = secrets.BackendFile
	state.values[secretsBackendKey] = file
	assert.Equal(t, sourcesview.BackendName(secrets.BackendFile), state.advancedLines()[8].value.text)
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
