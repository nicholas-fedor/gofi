// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/sources/radio/browser"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// browseFilters are what a query of Browse asks for besides its search text. A filter left ""
// matches every station.
type browseFilters struct {
	// tag is the tag the stations have, such as eclectic.
	tag string
	// country is the stations' two-letter country code, such as GB.
	country string
	// language is a language the stations speak, such as english.
	language string
	// codec is the stations' codec, such as MP3.
	codec string
	// sort is the order of the stations.
	sort browseSort
}

// browseSort is an order of the stations Browse finds.
type browseSort int

// pickKind is one of the pickers of Browse: a filter or the sort.
type pickKind int

// browsePicker is the picker whose menu is open, and the cursor in its menu.
type browsePicker struct {
	// kind is the picker.
	kind pickKind
	// cursor is the position of the highlighted choice.
	cursor int
	// open reports whether the menu shows. While it does, it takes every key press.
	open bool
}

// browseChoice is one entry of a picker's menu.
type browseChoice struct {
	// name is what the menu shows, such as the United Kingdom.
	name string
	// value is what the filter takes, such as GB, or "" for any.
	value string
	// count is how many working stations have the choice, or 0 when the menu shows no count.
	count int
	// note reports whether the entry says the list is loading or failed, which is no choice.
	note bool
}

// browseList is a tag, country or language list a picker offers, as far as it has loaded.
type browseList struct {
	// err is why the list could not be loaded, or nil.
	err error
	// choices are the entries, most stations first.
	choices []browseChoice
	// loading reports whether the list is on its way.
	loading bool
}

// browseListMsg delivers the tag, country or language list a picker offers, or why it could not
// be loaded.
type browseListMsg struct {
	// err is the failure, or nil.
	err error
	// counts are the entries, as the directory lists them.
	counts []browser.Count
	// kind is the picker.
	kind pickKind
}

// Sorts of Browse, as its sort picker offers them.
const (
	// browsePopular puts the stations with the most votes first.
	browsePopular browseSort = iota + 1
	// browseClicked puts the stations started most in the last day first.
	browseClicked
	// browseByName sorts the stations by name.
	browseByName
)

// Pickers of Browse, in the order the left and right keys move through them.
const (
	// pickTag picks a tag.
	pickTag pickKind = iota + 1
	// pickCountry picks a country.
	pickCountry
	// pickLanguage picks a language.
	pickLanguage
	// pickCodec picks a codec.
	pickCodec
	// pickSort picks the order.
	pickSort
)

// Copy of the pickers, from the Browse board.
const (
	// anyCopy is a filter that matches every station.
	anyCopy = "any"
	// popularCopy names browsePopular.
	popularCopy = "Popular"
	// clickedCopy names browseClicked.
	clickedCopy = "Most clicked"
	// nameCopy names browseByName, as the Name field of the station dialogs does.
	nameCopy = form.NameCopy
	// listLoadingCopy is the entry of a menu whose list is on its way.
	listLoadingCopy = style.GlyphLoading + " loading…"
	// listFailedCopy is the entry of a menu whose list could not be loaded.
	listFailedCopy = style.GlyphFailed + " " + browseOfflineCopy
	// pickPage is how far page up and page down move a picker's cursor.
	pickPage = 10
)

// anyChoice returns the entry of a filter's menu that matches every station.
//
// Returns:
//   - browseChoice: the entry.
func anyChoice() browseChoice {
	return browseChoice{name: anyCopy, value: "", count: 0, note: false}
}

// shows reports whether a choice is the one a picker shows, so its menu opens on it.
//
// Parameters:
//   - current: what the picker shows, as browseFilters.value gives it.
//
// Returns:
//   - bool: whether the choice is the one in use. A row that says the list is loading or failed
//     is never in use.
func (c browseChoice) shows(current string) bool {
	return !c.note && (c.value == current || (c.value == "" && current == anyCopy))
}

// name returns what the sort picker shows for a sort.
//
// Returns:
//   - string: such as Popular.
func (o browseSort) name() string {
	switch o {
	case browseClicked:
		return clickedCopy
	case browseByName:
		return nameCopy
	case browsePopular:
		return popularCopy
	default:
		return popularCopy
	}
}

// order returns how the directory names a sort.
//
// Returns:
//   - browser.Order: the order.
//   - bool: whether the order runs from the most down.
func (o browseSort) order() (browser.Order, bool) {
	switch o {
	case browseClicked:
		return browser.OrderClicks, true
	case browseByName:
		return browser.OrderName, false
	case browsePopular:
		return browser.OrderVotes, true
	default:
		return browser.OrderVotes, true
	}
}

// label returns the label a picker shows before its value.
//
// Returns:
//   - string: such as tag.
func (k pickKind) label() string {
	switch k {
	case pickTag:
		return "tag"
	case pickCountry:
		return "country"
	case pickLanguage:
		return "language"
	case pickCodec:
		return "codec"
	case pickSort:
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
//   - pickKind: the picker.
func (k pickKind) step(by int) pickKind {
	count := int(pickSort)

	return pickKind((int(k)-1+by+count)%count + 1)
}

// query returns the directory's query for one page of the stations.
//
// Parameters:
//   - name: the search text.
//   - index: the page's place in the listing.
//   - size: how many stations a page holds.
//
// Returns:
//   - browser.Query: the query.
func (f *browseFilters) query(name string, index, size int) browser.Query {
	order, reverse := f.sort.order()

	return browser.Query{
		Name: name, Tag: f.tag, Country: "", CountryCode: f.country, Language: f.language, Codec: f.codec,
		Order: order, BitrateMin: 0, Limit: size, Offset: index * size, Reverse: reverse,
	}
}

// value returns what a picker shows: the filter's value, any for a filter left unset, or the
// sort's name.
//
// Parameters:
//   - kind: the picker.
//
// Returns:
//   - string: the value.
func (f *browseFilters) value(kind pickKind) string {
	var value string

	switch kind {
	case pickTag:
		value = f.tag
	case pickCountry:
		value = f.country
	case pickLanguage:
		value = f.language
	case pickCodec:
		value = f.codec
	case pickSort:
		return f.sort.name()
	default:
		return ""
	}

	if value == "" {
		return anyCopy
	}

	return value
}
