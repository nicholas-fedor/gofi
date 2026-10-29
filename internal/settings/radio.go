// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

// radioDefs returns the settings of internet radio. Playing a station found on radio-browser.info
// tells the directory it started, as the directory asks its apps to. It does so until the user
// turns that off.
//
// Returns:
//   - []Def: the settings, in list order.
func radioDefs() []Def {
	return []Def{
		{
			Key:     ReportClicksKey,
			Doc:     "Whether playing a station from radio-browser.info tells radio-browser.info it started",
			Kind:    KindBool,
			Default: textOn,
			Choices: nil,
			Bounds:  nil,
			Restart: false,
		},
	}
}
