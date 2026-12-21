// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
)

// TestArticlesPicker covers the Sort without picker. It reads Default for the default words, None
// for no words, and the words themselves otherwise. Its menu offers Default, None, and Custom words
// set apart by a rule, with the cursor on the entry that matches the setting.
func TestArticlesPicker(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		// name names the case.
		name string
		// held is the setting's value.
		held string
		// text is what the closed picker reads.
		text string
		// chosen is the menu entry that matches the setting.
		chosen int
	}{
		{name: "default", held: catalog.DefaultArticles().String(), text: defaultArticlesCopy, chosen: defaultEntry},
		{name: "none", held: "", text: noArticlesCopy, chosen: noneEntry},
		{name: "custom", held: "Der  Die Das", text: "Der Die Das", chosen: customEntry},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			state, host, _ := boardSection()
			host.Write(settings.LibraryArticlesKey, tt.held)

			value := state.articlesValue()
			assert.Equal(t, tt.text, value.Text)
			assert.Equal(t, pane.ValuePicker, value.Kind)

			menu := state.articlesMenu()
			assert.Equal(t, []string{defaultArticlesCopy, noArticlesCopy, customArticlesCopy}, menuNames(menu))
			assert.Equal(t, tt.chosen, menu.Chosen)
			assert.Equal(t, tt.chosen, menu.Cursor)
			assert.True(t, menu.Ruled)
			assert.True(t, menu.Rows[customEntry].Custom)
		})
	}
}

// TestArticlesEdit covers Custom words, which edits the words held in the row's field.
func TestArticlesEdit(t *testing.T) {
	t.Parallel()

	state, host, _ := boardSection()
	host.Write(settings.LibraryArticlesKey, "The A")

	state.articlesMenu().Edit()
	assert.True(t, host.Editing(settings.LibraryArticlesKey))
	assert.Equal(t, pane.ValueField, state.articlesValue().Kind)
	assert.Equal(t, "The A", host.Edit.Input.Text())
}

// menuNames returns the names of a picker menu's entries from the top down.
//
// Parameters:
//   - menu: the menu.
//
// Returns:
//   - []string: the names.
func menuNames(menu *pane.PickerMenu) []string {
	names := make([]string, 0, len(menu.Rows))
	for _, row := range menu.Rows {
		names = append(names, row.Name)
	}

	return names
}
