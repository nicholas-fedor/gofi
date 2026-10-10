// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/sources/radio/browser"
)

// TestBrowseSorts covers each sort's name and how the directory orders it, an unknown sort
// reading as the most popular.
func TestBrowseSorts(t *testing.T) {
	t.Parallel()

	// tests lists a sort, its name, the directory's order and whether it runs from the most.
	tests := []struct {
		order   browser.Order
		name    string
		sort    browseSort
		reverse bool
	}{
		{browser.OrderVotes, popularCopy, browsePopular, true},
		{browser.OrderClicks, clickedCopy, browseClicked, true},
		{browser.OrderName, nameCopy, browseByName, false},
		{browser.OrderVotes, popularCopy, 0, true},
	}

	for _, tt := range tests {
		order, reverse := tt.sort.order()
		assert.Equal(t, tt.order, order, tt.name)
		assert.Equal(t, tt.reverse, reverse, tt.name)
		assert.Equal(t, tt.name, tt.sort.name())
	}
}

// TestPickKinds covers each picker's label and the left and right steps around them.
func TestPickKinds(t *testing.T) {
	t.Parallel()

	labels := map[pickKind]string{
		pickTag: "tag", pickCountry: "country", pickLanguage: "language", pickCodec: "codec", pickSort: "sort", 0: "",
	}

	for kind, label := range labels {
		assert.Equal(t, label, kind.label())
	}

	assert.Equal(t, pickCountry, pickTag.step(1))
	assert.Equal(t, pickSort, pickTag.step(-1))
	assert.Equal(t, pickTag, pickSort.step(1))
}

// TestBrowseFilterQuery covers the filters making the directory's query of a page, and the
// values the pickers show.
func TestBrowseFilterQuery(t *testing.T) {
	t.Parallel()

	filters := browseFilters{tag: "jazz", country: "FR", language: "french", codec: "AAC", sort: browseClicked}

	assert.Equal(t, browser.Query{
		Name: "fip", Tag: "jazz", CountryCode: "FR", Language: "french", Codec: "AAC", Order: browser.OrderClicks,
		Limit: 50, Offset: 100, Reverse: true,
	}, filters.query("fip", 2, 50))

	for kind, want := range map[pickKind]string{
		pickTag: "jazz", pickCountry: "FR", pickLanguage: "french", pickCodec: "AAC", pickSort: clickedCopy, 0: "",
	} {
		assert.Equal(t, want, filters.value(kind))
	}

	assert.Equal(t, anyCopy, (&browseFilters{sort: browsePopular}).value(pickTag))
}

// TestBrowseChoiceShows covers the choice a picker's menu opens on: any for a filter left
// unset, the value in use, and never a row that says a list is loading.
func TestBrowseChoiceShows(t *testing.T) {
	t.Parallel()

	assert.True(t, anyChoice().shows(anyCopy))
	assert.True(t, browseChoice{name: "France", value: "FR"}.shows("FR"))
	assert.False(t, browseChoice{name: "France", value: "FR"}.shows(anyCopy))
	assert.False(t, browseChoice{name: listLoadingCopy, value: "", note: true}.shows(anyCopy))
}
