// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"math"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/doctor"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	welcomedialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/welcome"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/nowplaying"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// Settings the Playback, Desktop and Advanced sections show.
const (
	// sampleRateKey is the output sample rate.
	sampleRateKey = "audio.sample_rate"
	// replayGainKey is the ReplayGain mode.
	replayGainKey = "audio.replaygain"
	// preampKey is the ReplayGain preamp.
	preampKey = "audio.replaygain_preamp"
	// clipKey is whether ReplayGain is kept from clipping.
	clipKey = "audio.replaygain_clip"
	// fallbackGainKey is the gain of tracks without ReplayGain data.
	fallbackGainKey = "audio.replaygain_fallback"
	// notificationsKey is whether a desktop notification shows when the track changes.
	notificationsKey = "notifications.enabled"
	// trayKey is whether gofi shows its icon in the system tray.
	trayKey = "desktop.tray"
	// autostartKey is whether gofi starts in the background at login.
	autostartKey = "desktop.autostart"
	// quitKeyKey is what q does in the TUI.
	quitKeyKey = "ui.q"
	// resumeKey is whether the TUI of gofi serve opens as it was left.
	resumeKey = "ui.resume"
	// terminalKey is the terminal the tray icon and the widget open gofi in.
	terminalKey = "desktop.terminal"
	// mouseKey is whether gofi takes the mouse.
	mouseKey = "ui.mouse"
	// gainStep is how far one press of a gain stepper moves it, in dB.
	gainStep = 0.5
)

// Copy of the Playback, Desktop and Advanced sections, from their boards.
const (
	// restartCopy says a change takes effect once gofi starts again.
	restartCopy = "Applies after a restart."
	// sampleRateCopy labels the sample rate.
	sampleRateCopy = "Sample rate"
	// sampleRateHintCopy follows the sample rate.
	sampleRateHintCopy = "Auto plays each track at its own rate. " + restartCopy
	// autoRateCopy names the sample rate that follows each track.
	autoRateCopy = "Auto"
	// outputHintCopy follows the audio output.
	outputHintCopy = "In use now."
	// replayGainHintCopy follows the ReplayGain mode.
	replayGainHintCopy = "Auto uses album gain next to a track from the same album."
	// preampCopy labels the preamp.
	preampCopy = "Preamp"
	// preampHintCopy starts the line below the preamp, before its range.
	preampHintCopy = "Added to each track’s gain, "
	// clipCopy labels the clip limit.
	clipCopy = "Prevent clipping"
	// clipHintCopy follows the clip limit.
	clipHintCopy = "Lowers the gain where a peak would clip."
	// fallbackGainCopy labels the fallback gain.
	fallbackGainCopy = "Fallback gain"
	// fallbackHintCopy starts the line below the fallback gain, before its range.
	fallbackHintCopy = "For tracks without ReplayGain data, "
	// trackChangesCopy labels the desktop notifications.
	trackChangesCopy = "Track changes"
	// trackChangesHintCopy follows the desktop notifications.
	trackChangesHintCopy = "A desktop notification shows when the track changes."
	// trayCopy labels the tray icon.
	trayCopy = "Tray icon"
	// trayHintCopy follows the tray icon.
	trayHintCopy = "An icon in the system tray with the player’s controls."
	// autostartCopy labels the start at login.
	autostartCopy = "Start at login"
	// autostartHintCopy follows the start at login.
	autostartHintCopy = "gofi starts in the background when you log in."
	// closeWithQCopy labels what q does.
	closeWithQCopy = "Close with q"
	// closeWithQHintCopy follows what q does.
	closeWithQHintCopy = "Q always quits gofi."
	// keepPlayingCopy is the pill of q closing the TUI while gofi keeps playing.
	keepPlayingCopy = "Keep playing"
	// quitGofiCopy is the pill of q quitting gofi.
	quitGofiCopy = "Quit gofi"
	// resumeCopy labels whether the TUI opens as it was left.
	resumeCopy = "Reopen where you left off"
	// resumeHintCopy follows whether the TUI opens as it was left.
	resumeHintCopy = "The TUI opens as you left it."
	// terminalCopy labels the terminal.
	terminalCopy = "Terminal"
	// terminalHintCopy follows the terminal.
	terminalHintCopy = "Opens gofi from the tray icon and the widget."
	// statusCopy labels the desktop check.
	statusCopy = "Status"
	// desktopHintCopy follows the desktop check.
	desktopHintCopy = "As gofi doctor reports it."
	// noDesktopCopy fills the Desktop section on a system with none of its features.
	noDesktopCopy = "No desktop settings on this system."
	// coverArtCopy labels how covers draw.
	coverArtCopy = "Cover art"
	// coverArtHintCopy follows how covers draw.
	coverArtHintCopy = "Auto uses kitty graphics or sixel where the terminal has them."
	// mouseCopy labels the mouse setting.
	mouseCopy = "Mouse"
	// mouseHintCopy follows the mouse setting.
	mouseHintCopy = "Off leaves the mouse to the terminal. " + restartCopy
	// secretsCopy labels where credentials are kept.
	secretsCopy = "Secrets"
	// secretsHintCopy follows where credentials are kept.
	secretsHintCopy = "Set with gofi auth init or the keyring dialog. " + restartCopy
	// welcomeAgainCopy is the button that shows the first run again.
	welcomeAgainCopy = "Show the welcome again"
	// welcomeHintCopy follows the first run.
	welcomeHintCopy = "Music folders, servers and the theme."
	// logLevelCopy labels the log level.
	logLevelCopy = "Log level"
	// logLevelHintCopy follows the log level.
	logLevelHintCopy = "Set at start with --log-level, --debug or GOFI_LOG_LEVEL."
	// rangeFromCopy starts the range of a number.
	rangeFromCopy = "from "
	// rangeToCopy comes between the ends of a range.
	rangeToCopy = " to "
	// rangeEndCopy ends the line of a range.
	rangeEndCopy = "."
)

// advancedLines returns the lines of the Advanced section: the mouse, how covers draw, where
// credentials are kept, the button that shows the first run again, gofi's directories and the
// log level.
//
// Returns:
//   - []paneLine: the lines.
func (s *State) advancedLines() []paneLine {
	pane := newPaneRows(sectionNames()[SectionAdvanced], "", nil)

	pane.toggle(mouseCopy, mouseHintCopy, mouseKey, s.values)

	covers := choiceAct(coverArtKey, s.values[coverArtKey].Def.Choices...)
	pane.add(coverArtCopy, coverArtHintCopy, pillsValue(s.chosenOf(covers), "Auto", "Kitty", "Sixel", "Blocks"), covers)
	pane.add(secretsCopy, secretsHintCopy,
		textValue("", theme.Text, sourcesview.BackendName(s.values.text(secretsBackendKey)), theme.TextMuted), nil)
	pane.add(welcomedialog.Crumb, welcomeHintCopy, buttonsValue(welcomeAgainCopy), pressAct(func(int) tea.Cmd {
		return action(ActionWelcome, "")
	}))
	pane.group()

	for _, dir := range []struct{ label, path string }{
		{"Data", s.deps.Dirs.Data},
		{"Config", s.deps.Dirs.Config},
		{"Cache", s.deps.Dirs.Cache},
		{"State", s.deps.Dirs.State},
	} {
		pane.path(dir.label, format.HomePath(dir.path))
	}

	pane.blank()
	pane.path(logLevelCopy, s.deps.LogLevel)
	pane.hint(logLevelHintCopy)

	return pane.lines
}

// checkDesktop runs the doctor's check of the desktop outside the update loop, the first time
// the Desktop section shows.
//
// Returns:
//   - tea.Cmd: the check, which delivers a DesktopMsg, or nil when it ran already or the
//     view has nothing to check with.
func (s *State) checkDesktop() tea.Cmd {
	probe := s.deps.Probe
	if probe == nil || s.desktop.asked {
		return nil
	}

	s.desktop.asked = true

	return s.deps.Run(func(ctx context.Context) tea.Msg {
		return DesktopMsg{check: doctor.CheckDesktop(ctx, probe)}
	})
}

// desktopValue returns how the Status row shows the doctor's check: what passed after a ✓,
// what works with limits after a ▲, or the failure after a ×, and checking while it runs.
//
// Returns:
//   - paneValue: the value, or no value when the view has nothing to check with.
func (s *State) desktopValue() paneValue {
	check := &s.desktop.check

	switch {
	case !s.desktop.asked:
		return noValue()
	case !s.desktop.done:
		return textValue(style.GlyphLoading, theme.Accent, sourcesview.CheckingCopy, theme.TextMuted)
	case check.Err != nil:
		return textValue(style.GlyphFailed, theme.Error, check.Err.Error(), theme.TextMuted)
	case check.Warn != "":
		return textValue(style.GlyphSignIn, theme.Warning, check.Warn, theme.TextMuted)
	default:
		return textValue(style.GlyphDone, theme.Success, check.Detail, theme.TextMuted)
	}
}

// gainRow appends the stepper of a gain in dB, with its range after the hint.
//
// Parameters:
//   - pane: the pane.
//   - label: the row's label.
//   - hint: the hint, before the range.
//   - key: the setting.
func (s *State) gainRow(pane *paneRows, label, hint, key string) {
	lo, hi := s.values.bounds(key)

	pane.add(label, hint+rangeFromCopy+signed(lo)+rangeToCopy+signed(hi)+format.DecibelUnit+rangeEndCopy,
		stepperValue(format.Decibels(s.values.number(key))), stepAct(key, gainStep, lo, hi))
}

// desktopLines returns the lines of the Desktop section, each where the system supports it: the
// desktop notifications, the tray icon and the start at login, which the integrations need, what
// q does and whether the TUI reopens as it was left, which opening the TUI of gofi serve needs,
// then the terminal and the desktop as gofi doctor reports it, which the integrations need. A
// system with none of them reads so.
//
// Returns:
//   - []paneLine: the lines.
func (s *State) desktopLines() []paneLine {
	pane := newPaneRows(sectionNames()[SectionDesktop], "", nil)
	can := s.deps.Platform

	if can.Integrations {
		pane.toggle(trackChangesCopy, trackChangesHintCopy, notificationsKey, s.values)
		pane.toggle(trayCopy, trayHintCopy, trayKey, s.values)
		pane.toggle(autostartCopy, autostartHintCopy, autostartKey, s.values)
	}

	if can.Attach {
		quit := choiceAct(quitKeyKey, s.values[quitKeyKey].Def.Choices...)
		pane.add(closeWithQCopy, closeWithQHintCopy, pillsValue(s.chosenOf(quit), keepPlayingCopy, quitGofiCopy), quit)
		pane.toggle(resumeCopy, resumeHintCopy, resumeKey, s.values)
	}

	if can.Integrations {
		pane.add(terminalCopy, terminalHintCopy, s.pickerValue(), menuAct(terminalKey))
		pane.group()
		pane.add(statusCopy, desktopHintCopy, s.desktopValue(), nil)
	}

	if !can.Integrations && !can.Attach {
		pane.hint(noDesktopCopy)
	}

	return pane.lines
}

// playbackLines returns the lines of the Playback section: the sample rate and the output, then
// ReplayGain's mode, preamp, clip limit and fallback gain.
//
// Returns:
//   - []paneLine: the lines.
func (s *State) playbackLines() []paneLine {
	pane := newPaneRows(sectionNames()[SectionPlayback], "", nil)

	rate := choiceAct(sampleRateKey, s.values[sampleRateKey].Def.Choices...)
	pane.add(sampleRateCopy, sampleRateHintCopy, stepperValue(rateLabel(s.values.text(sampleRateKey))), rate)

	output := noValue()
	if text := format.Output(s.deps.Output); text != "" {
		output = textValue("", theme.Text, text, theme.TextMuted)
	}

	pane.add(nowplaying.OutputLabel, outputHintCopy, output, nil)
	pane.group()

	mode := choiceAct(replayGainKey, s.values[replayGainKey].Def.Choices...)
	pane.add(
		nowplaying.GainLabel, replayGainHintCopy, pillsValue(s.chosenOf(mode), "Off", "Track", "Album", "Auto"), mode,
	)
	s.gainRow(pane, preampCopy, preampHintCopy, preampKey)
	pane.toggle(clipCopy, clipHintCopy, clipKey, s.values)
	s.gainRow(pane, fallbackGainCopy, fallbackHintCopy, fallbackGainKey)

	return pane.lines
}

// rateLabel returns how the sample rate stepper names a rate.
//
// Parameters:
//   - choice: the setting's text, auto or a rate in Hz.
//
// Returns:
//   - string: Auto, or the rate, such as 44.1 kHz.
func rateLabel(choice string) string {
	hz, err := strconv.Atoi(choice)
	if err != nil {
		return autoRateCopy
	}

	return format.Rate(hz)
}

// signed formats a whole number with its sign, as the ranges of the gains read: −15 with the
// minus sign, +15, or 0.
//
// Parameters:
//   - number: the number.
//
// Returns:
//   - string: the number.
func signed(number float64) string {
	whole := strconv.Itoa(int(math.Abs(math.Round(number))))

	switch {
	case number < 0:
		return format.Minus + whole
	case number > 0:
		return format.Plus + whole
	default:
		return whole
	}
}

// stepAct returns the act of a stepper of a number setting.
//
// Parameters:
//   - key: the setting.
//   - step: how far one press moves it.
//   - lo: the least value.
//   - hi: the greatest value.
//
// Returns:
//   - *paneAct: the act.
func stepAct(key string, step, lo, hi float64) *paneAct {
	return &paneAct{press: nil, key: key, choices: nil, step: step, lo: lo, hi: hi, kind: actStepper}
}
