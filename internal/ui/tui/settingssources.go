// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources"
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
		for i := range view.lineup.list {
			src := &view.lineup.list[i]
			key := src.Key

			status := view.statusOf(src)
			if key == sources.LocalKey {
				status = view.localCard(src).status
			}

			pane.item(src.Name, []paneCell{
				{text: kindCopy(src.Kind), at: sourceKindInset, tone: theme.TextDim},
				{text: status.mark + " " + status.word, at: sourceStatusInset, tone: status.tone},
			}, textValue("", theme.Text, searchWord(src), theme.Text), flipAct(func(int) tea.Cmd {
				return view.toggleKey(key)
			}))
		}
	}

	pane.rule()
	pane.hint(sourcesNoteCopy)

	return pane.lines
}
