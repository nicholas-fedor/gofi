// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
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

// sourcesLines returns the lines of the Sources section: the button that opens the Sources view,
// and each source with its kind, its status as its card shows it, and whether it is in search,
// which the arrows and enter change through the Sources view's admin.
//
// Returns:
//   - []paneLine: the lines.
func (s *settingsState) sourcesLines() []paneLine {
	pane := newPaneRows(settingsSections()[sectionSources], openSourcesCopy, func(int) tea.Cmd {
		return settingsAction(actionOpenSources, "")
	})

	pane.add(inSearchLabelCopy, inSearchHintCopy, noValue(), nil)
	pane.rule()

	if view := s.live.sources; view != nil {
		for _, src := range view.Sources() {
			key := src.Key
			badge := view.Badge(&src)

			pane.item(src.Name, []paneCell{
				{text: src.KindName(), at: sourceKindInset, tone: theme.TextDim},
				{text: badge.Mark + " " + badge.Word, at: sourceStatusInset, tone: badge.Tone},
			}, textValue("", theme.Text, src.SearchWord(), theme.Text), flipAct(func(int) tea.Cmd {
				return view.ToggleSearch(key)
			}))
		}
	}

	pane.rule()
	pane.hint(sourcesNoteCopy)

	return pane.lines
}
