// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

// refreshHoursMax is the longest wait between refreshes of the podcasts' feeds: a week.
const refreshHoursMax = 7 * 24

// podcastDefs returns the settings of the podcasts. The running gofi refreshes each podcast's
// feed every 6 hours by default, which finds a daily show's new episode the same day without
// asking its server often.
//
// Returns:
//   - []Def: the settings, in list order.
func podcastDefs() []Def {
	return []Def{
		{
			Key:     "podcasts.refresh_hours",
			Doc:     "Hours between refreshes of the podcasts' feeds while gofi runs, from 1 to 168",
			Kind:    KindInt,
			Default: "6",
			Choices: nil,
			Bounds:  &Bounds{Min: 1, Max: refreshHoursMax},
			Restart: false,
		},
	}
}
