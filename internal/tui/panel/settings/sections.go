// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"math"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/doctor"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// gainStep is how far one press of a gain stepper moves it, in dB.
const gainStep = 0.5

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

// Copy and layout of the Sources section, from its board.
const (
	// openSourcesCopy is the button that opens the Sources view.
	openSourcesCopy = "Open Sources view"
	// inSearchLabelCopy labels the sources' search.
	inSearchLabelCopy = "In search"
	// inSearchHintCopy follows the sources' search.
	inSearchHintCopy = "Which sources a search of every source asks."
	// sourcesNoteCopy follows the list of sources.
	sourcesNoteCopy = "Add, edit, test, sign in and remove sources on the Sources view."
	// sourceKindInset is where a source's kind starts in the pane.
	sourceKindInset = 15
	// sourceStatusInset is where a source's status starts in the pane.
	sourceStatusInset = 27
)

// advancedLines returns the lines of the Advanced section: the mouse, how covers draw, where
// credentials are kept, the button that shows the first run again, gofi's directories and the
// log level.
//
// Returns:
//   - []paneLine: the lines.
func (s *State) advancedLines() []paneLine {
	pane := newPaneRows(sectionNames()[SectionAdvanced], "", nil)

	pane.toggle(mouseCopy, mouseHintCopy, settings.MouseKey, s.values)

	covers := choiceAct(settings.CoverArtKey, s.values[settings.CoverArtKey].Def.Choices...)
	pane.add(coverArtCopy, coverArtHintCopy, pillsValue(s.chosenOf(covers), "Auto", "Kitty", "Sixel", "Blocks"), covers)
	pane.add(secretsCopy, secretsHintCopy,
		textValue("", theme.Text, sourcecard.BackendName(s.values.Text(settings.SecretsBackendKey)),
			theme.TextMuted), nil)
	pane.add(caption.FirstRunLabel, welcomeHintCopy, buttonsValue(welcomeAgainCopy), pressAct(func(int) tea.Cmd {
		return tea.Batch(s.write(settings.FirstRunKey, settings.TextTrue), ask.Ask(ask.WelcomeMsg{}))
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

	return s.rt.Run(func(ctx context.Context) tea.Msg {
		return DesktopMsg{check: doctor.CheckDesktop(ctx, probe)}
	})
}

// desktopLines returns the lines of the Desktop section, each where the system supports it. The
// desktop notifications, the tray icon and the start at login need the integrations. What q does
// and whether the TUI reopens as it was left need a system that can open the TUI of gofi serve.
// The terminal and the desktop as gofi doctor reports it come last, and they need the
// integrations too. A system with none of them reads so.
//
// Returns:
//   - []paneLine: the lines.
func (s *State) desktopLines() []paneLine {
	pane := newPaneRows(sectionNames()[SectionDesktop], "", nil)
	can := s.deps.Platform

	if can.Integrations {
		pane.toggle(trackChangesCopy, trackChangesHintCopy, settings.NotificationsKey, s.values)
		pane.toggle(trayCopy, trayHintCopy, settings.TrayKey, s.values)
		pane.toggle(autostartCopy, autostartHintCopy, settings.AutostartKey, s.values)
	}

	if can.Attach {
		quit := choiceAct(settings.QActionKey, s.values[settings.QActionKey].Def.Choices...)
		pane.add(closeWithQCopy, closeWithQHintCopy, pillsValue(s.chosenOf(quit), keepPlayingCopy, quitGofiCopy), quit)
		pane.toggle(resumeCopy, resumeHintCopy, settings.ResumeKey, s.values)
	}

	if can.Integrations {
		pane.add(terminalCopy, terminalHintCopy, s.pickerValue(), menuAct(settings.TerminalKey))
		pane.group()
		pane.add(statusCopy, desktopHintCopy, s.desktopValue(), nil)
	}

	if !can.Integrations && !can.Attach {
		pane.hint(noDesktopCopy)
	}

	return pane.lines
}

// desktopValue returns how the Status row shows the doctor's check. What passed shows after a ✓,
// and what works with limits after a ▲. A failure shows after a ×. While the check runs, the row
// says checking.
//
// Returns:
//   - paneValue: the value, or no value when the view has nothing to check with.
func (s *State) desktopValue() paneValue {
	check := &s.desktop.check

	switch {
	case !s.desktop.asked:
		return noValue()
	case !s.desktop.done:
		return textValue(style.GlyphLoading, theme.Accent, sourcecard.CheckingCopy, theme.TextMuted)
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
	lo, hi := s.values.Bounds(key)

	pane.add(label, hint+rangeFromCopy+signed(lo)+rangeToCopy+signed(hi)+format.DecibelUnit+rangeEndCopy,
		stepperValue(format.Decibels(s.values.Number(key))), stepAct(key, gainStep, lo, hi))
}

// playbackLines returns the lines of the Playback section: the sample rate and the output, then
// ReplayGain's mode, preamp, clip limit and fallback gain.
//
// Returns:
//   - []paneLine: the lines.
func (s *State) playbackLines() []paneLine {
	pane := newPaneRows(sectionNames()[SectionPlayback], "", nil)

	pane.add(sampleRateCopy, sampleRateHintCopy, s.ratePickerValue(), menuAct(settings.SampleRateKey))

	output := noValue()
	if text := caption.Output(s.deps.Output); text != "" {
		output = textValue("", theme.Text, text, theme.TextMuted)
	}

	pane.add(caption.OutputLabel, outputHintCopy, output, nil)
	pane.group()

	mode := choiceAct(settings.ReplayGainKey, s.values[settings.ReplayGainKey].Def.Choices...)
	pane.add(
		caption.GainLabel, replayGainHintCopy, pillsValue(s.chosenOf(mode), "Off", "Track", "Album", "Auto"), mode,
	)
	s.gainRow(pane, preampCopy, preampHintCopy, settings.ReplayGainPreampKey)
	pane.toggle(clipCopy, clipHintCopy, settings.ReplayGainClipKey, s.values)
	s.gainRow(pane, fallbackGainCopy, fallbackHintCopy, settings.ReplayGainFallbackKey)

	return pane.lines
}

// sourcesLines returns the lines of the Sources section. The button that opens the Sources view
// comes first. Each source follows with its kind, its status as its card shows it, and whether it
// is in search. The arrows and enter change the search through the Sources view's admin.
//
// Returns:
//   - []paneLine: the lines.
func (s *State) sourcesLines() []paneLine {
	pane := newPaneRows(sectionNames()[SectionSources], openSourcesCopy, func(int) tea.Cmd {
		return action(ActionOpenSources)
	})

	pane.add(inSearchLabelCopy, inSearchHintCopy, noValue(), nil)
	pane.rule()

	if listed := s.deps.Sources; listed != nil {
		for _, src := range listed.Sources() {
			key := src.Key
			badge := listed.Badge(&src)

			pane.item(src.Name, []paneCell{
				{text: src.KindName(), at: sourceKindInset, tone: theme.TextDim},
				{text: badge.Mark + " " + badge.Word, at: sourceStatusInset, tone: badge.Tone},
			}, textValue("", theme.Text, src.SearchWord(), theme.Text), flipAct(func(int) tea.Cmd {
				return listed.ToggleSearch(key)
			}))
		}
	}

	pane.rule()
	pane.hint(sourcesNoteCopy)

	return pane.lines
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
