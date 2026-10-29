// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
)

// rateMenu returns the Sample rate menu: Auto and then each rate the setting offers. The cursor
// is on the one the setting holds.
//
// Returns:
//   - *pickerMenu: the menu.
func (s *State) rateMenu() *pickerMenu {
	choices := s.values[settings.SampleRateKey].Def.Choices
	rows := make([]pickerRow, 0, len(choices))
	held, chosen, longest := s.values.text(settings.SampleRateKey), 0, 0

	for i, choice := range choices {
		name := rateLabel(choice)

		rows = append(rows, pickerRow{name: name, value: choice, custom: false})
		longest = max(longest, len([]rune(name)))

		if choice == held {
			chosen = i
		}
	}

	// The names start after the mark, and a space follows the longest.
	width := menuInset - 1 + longest + 1

	return &pickerMenu{
		rows: rows, key: settings.SampleRateKey, width: width, cursor: chosen, chosen: chosen, ruled: false,
	}
}

// ratePickerValue returns the Sample rate row's picker, as wide as the rate it shows. The picker
// carries its menu while open.
//
// Returns:
//   - paneValue: the value.
func (s *State) ratePickerValue() paneValue {
	value := noValue()
	text := rateLabel(s.values.text(settings.SampleRateKey))

	value.text, value.kind, value.menu = text, valuePicker, s.menuOf(settings.SampleRateKey)
	value.width = len([]rune(text)) + pickerPad

	return value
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
