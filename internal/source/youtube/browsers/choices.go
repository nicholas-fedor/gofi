// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browsers

import (
	"cmp"
	"slices"
	"strings"
)

// Choice is one browser a picker offers to read cookies from.
type Choice struct {
	// Name is the browser by the name gofi records, such as brave.
	Name string
	// Profiles are the browser's profiles on this computer, the default first.
	Profiles []string
	// Found reports whether the browser keeps a profile on this computer.
	Found bool
}

// FallbackBrowser is the browser a picker starts on when none is found.
const FallbackBrowser = browserFirefox

// Choices returns the browsers a picker offers: every browser gofi reads cookies from, with Safari
// on macOS alone. The ones found on this computer come first and then the rest, each group by
// name.
//
// Parameters:
//   - found: the browsers found, or nil before they are known, which offers every browser as not
//     found.
//   - goos: the system, as [runtime.GOOS] names it.
//
// Returns:
//   - []Choice: the browsers.
func Choices(found []Found, goos string) []Choice {
	if found == nil {
		for _, name := range slices.Concat(Names(), Forks()) {
			found = append(found, Found{Browser: name, Profiles: nil, Found: false})
		}
	}

	choices := make([]Choice, 0, len(found))

	for i := range found {
		if found[i].Browser == browserSafari && goos != systemMac {
			continue
		}

		choices = append(choices, Choice{
			Name: found[i].Browser, Profiles: slices.Clone(found[i].Profiles), Found: found[i].Found,
		})
	}

	slices.SortStableFunc(choices, func(first, second Choice) int {
		if first.Found != second.Found {
			if first.Found {
				return -1
			}

			return 1
		}

		return cmp.Compare(strings.ToLower(Title(first.Name)), strings.ToLower(Title(second.Name)))
	})

	return choices
}

// StartChoice returns the browser a picker starts on: the first found, or Firefox when none is.
//
// Parameters:
//   - choices: the browsers, with the ones found on this computer first.
//
// Returns:
//   - int: the browser's place in choices.
func StartChoice(choices []Choice) int {
	if len(choices) > 0 && choices[0].Found {
		return 0
	}

	return max(slices.IndexFunc(choices, func(choice Choice) bool { return choice.Name == FallbackBrowser }), 0)
}
