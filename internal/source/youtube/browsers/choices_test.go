// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browsers

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// choiceNames returns the browsers of some choices by the names gofi records.
//
// Parameters:
//   - choices: the choices.
//
// Returns:
//   - []string: the names, in order.
func choiceNames(choices []Choice) []string {
	names := make([]string, 0, len(choices))
	for _, choice := range choices {
		names = append(names, choice.Name)
	}

	return names
}

// TestBrowserChoices covers the browsers a picker offers.
//
// The ones found come first and then the rest, each group by name as the copy writes it, with
// Safari on macOS alone. Before the browsers on the computer are known, every browser shows as not
// found and the picker starts on Firefox.
func TestBrowserChoices(t *testing.T) {
	t.Parallel()

	found := make([]Found, 0, len(browsers))
	found = append(found,
		Found{Browser: browserBrave, Profiles: []string{"Default"}, Found: true},
		Found{Browser: browserZen, Profiles: []string{"Work"}, Found: true},
	)

	for _, name := range []string{
		browserChrome, browserChromium, browserEdge, browserFirefox, browserFloorp, browserLibreWolf, browserOpera,
		browserVivaldi, browserWaterfox, browserWhale, browserSafari,
	} {
		found = append(found, Found{Browser: name, Profiles: nil, Found: false})
	}

	linux := Choices(found, "linux")
	assert.Equal(t, []string{
		"brave", "zen", "chrome", "chromium", "edge", "firefox", "floorp", "librewolf", "opera", "vivaldi",
		"waterfox", "whale",
	}, choiceNames(linux))
	assert.Equal(t, 0, StartChoice(linux), "the first found")
	assert.Equal(t, []string{"Default"}, linux[0].Profiles)

	mac := Choices(found, systemMac)
	assert.Contains(t, choiceNames(mac), "safari")

	none := Choices(nil, "linux")
	assert.False(t, none[StartChoice(none)].Found)
	assert.Equal(t, FallbackBrowser, none[StartChoice(none)].Name)
	assert.Equal(t, 0, StartChoice(nil))
}
