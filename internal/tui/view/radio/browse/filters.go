// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browse

import (
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// filters are what a query of Browse asks for besides its search text. A filter left "" matches
// every station.
type filters struct {
	// tag is the tag the stations have, such as eclectic.
	tag string
	// country is the stations' two-letter country code, such as GB.
	country string
	// language is a language the stations speak, such as english.
	language string
	// codec is the stations' codec, such as MP3.
	codec string
	// sort is the order of the stations.
	sort sortOrder
}

// sortOrder is an order of the stations Browse finds.
type sortOrder int

// Picker is one of the pickers of Browse: a filter or the sort.
type Picker int

// pickerMenu is the picker whose menu is open, and the cursor in its menu.
type pickerMenu struct {
	// kind is the picker.
	kind Picker
	// cursor is the position of the highlighted choice.
	cursor int
	// open reports whether the menu shows. While it does, it takes every key press.
	open bool
}

// choice is one entry of a picker's menu.
type choice struct {
	// name is what the menu shows, such as the United Kingdom.
	name string
	// value is what the filter takes, such as GB, or "" for any.
	value string
	// count is how many working stations have the choice, or 0 when the menu shows no count.
	count int
	// note reports whether the entry says the list is loading or failed, which is no choice.
	note bool
}

// choiceList is a tag, country or language list a picker offers, as far as it has loaded.
type choiceList struct {
	// err is why the list could not be loaded, or nil.
	err error
	// choices are the entries, most stations first.
	choices []choice
	// loading reports whether the list is on its way.
	loading bool
}

// Sorts of Browse, as its sort picker offers them.
const (
	// sortPopular puts the stations with the most votes first.
	sortPopular sortOrder = iota + 1
	// sortClicked puts the stations started most in the last day first.
	sortClicked
	// sortByName sorts the stations by name.
	sortByName
)

// Pickers of Browse, in the order the left and right keys move through them.
const (
	// PickTag picks a tag.
	PickTag Picker = iota + 1
	// PickCountry picks a country.
	PickCountry
	// PickLanguage picks a language.
	PickLanguage
	// PickCodec picks a codec.
	PickCodec
	// PickSort picks the order.
	PickSort
)

// Copy of the pickers, from the Browse board.
const (
	// anyCopy is a filter that matches every station.
	anyCopy = "any"
	// popularCopy names the sort that puts the stations with the most votes first.
	popularCopy = "Popular"
	// clickedCopy names the sort that puts the stations started most in the last day first.
	clickedCopy = "Most clicked"
	// nameCopy names the sort by name, as the Name field of the station dialogs does.
	nameCopy = form.NameCopy
	// listLoadingCopy is the entry of a menu whose list is on its way.
	listLoadingCopy = style.GlyphLoading + " loading…"
	// listFailedCopy is the entry of a menu whose list could not be loaded.
	listFailedCopy = style.GlyphFailed + " " + offlineCopy
	// pickPage is how far page up and page down move a picker's cursor.
	pickPage = 10
)

// anyChoice returns the entry of a filter's menu that matches every station.
//
// Returns:
//   - choice: the entry.
func anyChoice() choice {
	return choice{name: anyCopy, value: "", count: 0, note: false}
}

// shows reports whether a choice is the one a picker shows, so its menu opens on it.
//
// Parameters:
//   - current: what the picker shows, as filters.value gives it.
//
// Returns:
//   - bool: whether the choice is the one in use. A row that says the list is loading or failed
//     is never in use.
func (c choice) shows(current string) bool {
	return !c.note && (c.value == current || (c.value == "" && current == anyCopy))
}

// name returns what the sort picker shows for a sort.
//
// Returns:
//   - string: such as Popular.
func (o sortOrder) name() string {
	switch o {
	case sortClicked:
		return clickedCopy
	case sortByName:
		return nameCopy
	case sortPopular:
		return popularCopy
	default:
		return popularCopy
	}
}

// order returns how the directory names a sort.
//
// Returns:
//   - directory.Order: the order.
//   - bool: whether the order runs from the most down.
func (o sortOrder) order() (directory.Order, bool) {
	switch o {
	case sortClicked:
		return directory.OrderClicks, true
	case sortByName:
		return directory.OrderName, false
	case sortPopular:
		return directory.OrderVotes, true
	default:
		return directory.OrderVotes, true
	}
}

// label returns the label a picker shows before its value.
//
// Returns:
//   - string: such as tag.
func (k Picker) label() string {
	switch k {
	case PickTag:
		return "tag"
	case PickCountry:
		return "country"
	case PickLanguage:
		return "language"
	case PickCodec:
		return "codec"
	case PickSort:
		return "sort"
	default:
		return ""
	}
}

// step returns the picker next to k, around from the last to the first.
//
// Parameters:
//   - by: 1 for the picker after k, or -1 for the one before.
//
// Returns:
//   - Picker: the picker.
func (k Picker) step(by int) Picker {
	count := int(PickSort)

	return Picker((int(k)-1+by+count)%count + 1)
}

// query returns the directory query of one page of the stations named name, with the filters
// and the sort applied.
//
// Parameters:
//   - name: the search text, or "" for every name.
//   - offset: how many stations come before the page.
//   - limit: the most stations the page holds.
//
// Returns:
//   - directory.Query: the query.
func (f *filters) query(name string, offset, limit int) directory.Query {
	order, reverse := f.sort.order()

	return directory.Query{
		Name: name, Tag: f.tag, Country: "", CountryCode: f.country, Language: f.language, Codec: f.codec,
		Order: order, BitrateMin: 0, Limit: limit, Offset: offset, Reverse: reverse,
	}
}

// value returns what a picker shows. A filter shows its value, or any when it is left unset.
// The sort shows its name.
//
// Parameters:
//   - kind: the picker.
//
// Returns:
//   - string: the value.
func (f *filters) value(kind Picker) string {
	var value string

	switch kind {
	case PickTag:
		value = f.tag
	case PickCountry:
		value = f.country
	case PickLanguage:
		value = f.language
	case PickCodec:
		value = f.codec
	case PickSort:
		return f.sort.name()
	default:
		return ""
	}

	if value == "" {
		return anyCopy
	}

	return value
}
