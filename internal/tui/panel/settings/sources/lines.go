// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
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

// Lines returns the lines of the Sources section.
//
// The button that opens the Sources view comes first. Each source follows with its kind, its status
// as its card shows it, and whether it is in search. The arrows and enter change the search through
// the Sources view's admin.
//
// Parameters:
//   - title: the section's title.
//
// Returns:
//   - []pane.Line: the lines.
func (s *State) Lines(title string) []pane.Line {
	rows := pane.NewRows(title, openSourcesCopy, func(int) tea.Cmd {
		return ask.Ask(pane.ActionMsg{Act: pane.ActionOpenSources})
	})

	rows.Add(inSearchLabelCopy, inSearchHintCopy, pane.NoValue(), nil)
	rows.Rule()

	if listed := s.listed; listed != nil {
		for _, src := range listed.Sources() {
			key := src.Key
			badge := listed.Badge(&src)

			rows.Item(src.Name, []pane.Cell{
				{Text: src.KindName(), At: sourceKindInset, Tone: theme.TextDim},
				{Text: badge.Mark + " " + badge.Word, At: sourceStatusInset, Tone: badge.Tone},
			}, pane.TextValue("", theme.Text, src.SearchWord(), theme.Text), pane.FlipAct(func(int) tea.Cmd {
				return listed.ToggleSearch(key)
			}))
		}
	}

	rows.Rule()
	rows.Hint(sourcesNoteCopy)

	return rows.Lines()
}
