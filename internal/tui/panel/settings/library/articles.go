// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
)

// The Sort without row, its picker, and its menu, from the Library section's boards.
const (
	// articlesCopy labels the articles names sort without.
	articlesCopy = "Sort without"
	// articlesHintCopy follows the articles names sort without.
	articlesHintCopy = "Leading words names sort without, such as The in The Beatles."
	// defaultArticlesCopy names the default articles.
	defaultArticlesCopy = "Default"
	// noArticlesCopy names no articles.
	noArticlesCopy = "None"
	// customArticlesCopy is the menu entry that edits the words.
	customArticlesCopy = "Custom words…"
)

// Entries of the Sort without menu, from the top.
const (
	// defaultEntry is the default articles.
	defaultEntry = iota
	// noneEntry is no articles.
	noneEntry
	// customEntry edits the words.
	customEntry
)

// articlesValue returns the Sort without row's value, which is the row's field while the words are
// edited, or else the picker, with its menu while open.
//
// Returns:
//   - pane.Value: the value.
func (s *State) articlesValue() pane.Value {
	if s.host.Editing(settings.LibraryArticlesKey) {
		return s.host.FieldValue(settings.LibraryArticlesKey)
	}

	value := pane.NoValue()

	value.Text, value.Kind = s.articlesText(), pane.ValuePicker
	value.Menu, value.Width = s.host.MenuOf(settings.LibraryArticlesKey), pane.PickerWidth

	return value
}

// articlesText returns Default, None, or the words, as the closed picker shows them.
//
// Returns:
//   - string: the text.
func (s *State) articlesText() string {
	switch s.chosenArticles() {
	case defaultEntry:
		return defaultArticlesCopy
	case noneEntry:
		return noArticlesCopy
	default:
		return catalog.ParseArticles(s.host.Values().Text(settings.LibraryArticlesKey)).String()
	}
}

// chosenArticles returns the menu entry that matches the setting, which is the default articles,
// none, or other words.
//
// Returns:
//   - int: the entry.
func (s *State) chosenArticles() int {
	held := catalog.ParseArticles(s.host.Values().Text(settings.LibraryArticlesKey)).String()

	switch held {
	case catalog.DefaultArticles().String():
		return defaultEntry
	case "":
		return noneEntry
	default:
		return customEntry
	}
}

// articlesMenu returns the Sort without menu with the cursor on the entry that matches the setting.
// Its entries are Default, None, and Custom words set apart by a rule.
//
// Returns:
//   - *pane.PickerMenu: the menu.
func (s *State) articlesMenu() *pane.PickerMenu {
	rows := []pane.PickerRow{
		{Name: defaultArticlesCopy, Value: catalog.DefaultArticles().String(), Custom: false},
		{Name: noArticlesCopy, Value: "", Custom: false},
		{Name: customArticlesCopy, Value: "", Custom: true},
	}
	chosen := s.chosenArticles()

	return &pane.PickerMenu{
		Edit: s.editArticles, Rows: rows, Key: settings.LibraryArticlesKey, Width: pane.PickerWidth,
		Cursor: chosen, Chosen: chosen, Ruled: true,
	}
}

// editArticles edits the words in the Sort without row's field, from the ones held.
func (s *State) editArticles() {
	s.host.EditWith(settings.LibraryArticlesKey, s.host.Values().Text(settings.LibraryArticlesKey))
}
