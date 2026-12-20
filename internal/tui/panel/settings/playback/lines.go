// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"math"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/playback/equalizer"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// gainStep is how far one press of a gain stepper moves it, in dB.
const gainStep = 0.5

// Copy of the Playback section, from its board.
const (
	// sampleRateCopy labels the sample rate.
	sampleRateCopy = "Sample rate"
	// sampleRateHintCopy follows the sample rate.
	sampleRateHintCopy = "Auto plays each track at its own rate. " + pane.RestartCopy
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
	// equalizerHintCopy follows the equalizer.
	equalizerHintCopy = "Ten bands from 31 Hz to 16 kHz, for every source."
	// equalizerOffCopy is the equalizer's status while it is off.
	equalizerOffCopy = "Off"
	// editCopy is the button that opens the Equalizer dialog.
	editCopy = "Edit…"
)

// Lines returns the lines of the Playback section.
//
// The sample rate and the output come first, then ReplayGain's mode, preamp, clip limit and
// fallback gain, and last the equalizer, whose button opens the Equalizer dialog.
//
// Parameters:
//   - title: the section's title.
//
// Returns:
//   - []pane.Line: the lines.
func (s *State) Lines(title string) []pane.Line {
	rows := pane.NewRows(title, "", nil)
	values := s.host.Values()

	rows.Add(sampleRateCopy, sampleRateHintCopy, s.ratePickerValue(values),
		pane.MenuAct(settings.SampleRateKey, s.rateMenu))

	output := pane.NoValue()
	if text := caption.Output(s.output); text != "" {
		output = pane.TextValue("", theme.Text, text, theme.TextMuted)
	}

	rows.Add(caption.OutputLabel, outputHintCopy, output, nil)
	rows.Group()

	mode := pane.ChoiceAct(settings.ReplayGainKey, values[settings.ReplayGainKey].Def.Choices...)
	rows.Add(caption.GainLabel, replayGainHintCopy,
		pane.PillsValue(mode.Chosen(values), "Off", "Track", "Album", "Auto"), mode)
	gainRow(rows, values, preampCopy, preampHintCopy, settings.ReplayGainPreampKey)
	rows.Toggle(clipCopy, clipHintCopy, settings.ReplayGainClipKey, values)
	gainRow(rows, values, fallbackGainCopy, fallbackHintCopy, settings.ReplayGainFallbackKey)
	rows.Group()

	set := equalizer.FromValues(values)

	status := equalizerOffCopy
	if set.On {
		status = caption.CurveName(&set.Curve)
	}

	rows.Add(caption.EqualizerLabel, equalizerHintCopy, pane.StatusValue("", theme.Text, status, editCopy),
		pane.PressAct(func(int) tea.Cmd { return ask.Ask(ask.EqualizerMsg{Setting: set}) }))

	return rows.Lines()
}

// rateMenu returns the Sample rate menu, with Auto and then each rate the setting offers.
//
// The cursor is on the setting's value.
//
// Returns:
//   - *pane.PickerMenu: the menu.
func (s *State) rateMenu() *pane.PickerMenu {
	values := s.host.Values()
	choices := values[settings.SampleRateKey].Def.Choices
	rows := make([]pane.PickerRow, 0, len(choices))
	held, chosen, longest := values.Text(settings.SampleRateKey), 0, 0

	for i, choice := range choices {
		name := rateLabel(choice)

		rows = append(rows, pane.PickerRow{Name: name, Value: choice, Custom: false})
		longest = max(longest, len([]rune(name)))

		if choice == held {
			chosen = i
		}
	}

	// The names start after the mark, and a space follows the longest.
	width := pane.MenuInset - 1 + longest + 1

	return &pane.PickerMenu{
		Edit: nil, Rows: rows, Key: settings.SampleRateKey, Width: width, Cursor: chosen, Chosen: chosen,
		Ruled: false,
	}
}

// ratePickerValue returns the Sample rate row's picker, as wide as the rate it shows.
//
// The picker has its menu while open.
//
// Parameters:
//   - values: the settings.
//
// Returns:
//   - pane.Value: the value.
func (s *State) ratePickerValue(values settings.Values) pane.Value {
	value := pane.NoValue()
	text := rateLabel(values.Text(settings.SampleRateKey))

	value.Text, value.Kind, value.Menu = text, pane.ValuePicker, s.host.MenuOf(settings.SampleRateKey)
	value.Width = len([]rune(text)) + pane.PickerPad

	return value
}

// gainRow appends the stepper of a gain in dB, with its range after the hint.
//
// Parameters:
//   - rows: the pane.
//   - values: the settings.
//   - label: the row's label.
//   - hint: the hint, before the range.
//   - key: the setting.
func gainRow(rows *pane.Rows, values settings.Values, label, hint, key string) {
	lo, hi := values.Bounds(key)

	rows.Add(label, hint+pane.RangeFromCopy+signed(lo)+pane.RangeToCopy+signed(hi)+format.DecibelUnit+pane.RangeEndCopy,
		pane.StepperValue(format.Decibels(values.Number(key))), pane.StepAct(key, gainStep, lo, hi))
}

// rateLabel returns how the Sample rate picker and its menu name a rate.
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
