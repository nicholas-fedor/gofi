// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package filters

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
)

// TestBrowseSorts covers each sort's name and how the directory orders it, where an unknown sort
// reads as the most popular.
func TestBrowseSorts(t *testing.T) {
	t.Parallel()

	// tests lists a sort, its name, the directory's order, and whether it runs from the most.
	tests := []struct {
		order   directory.Order
		name    string
		sort    sortOrder
		reverse bool
	}{
		{directory.OrderVotes, popularCopy, sortPopular, true},
		{directory.OrderClicks, clickedCopy, sortClicked, true},
		{directory.OrderName, nameCopy, sortByName, false},
		{directory.OrderVotes, popularCopy, 0, true},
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

	labels := map[Picker]string{
		PickTag: "tag", PickCountry: "country", PickLanguage: "language", PickCodec: "codec", PickSort: "sort", 0: "",
	}

	for kind, label := range labels {
		assert.Equal(t, label, kind.Label())
	}

	assert.Equal(t, PickCountry, PickTag.Step(1))
	assert.Equal(t, PickSort, PickTag.Step(-1))
	assert.Equal(t, PickTag, PickSort.Step(1))
}

// TestBrowseFilterQuery covers the filters making the directory's query of a page, and the values
// the pickers show.
func TestBrowseFilterQuery(t *testing.T) {
	t.Parallel()

	asked := Filters{tag: "jazz", country: "FR", language: "french", codec: "AAC", sort: sortClicked}

	assert.Equal(t, directory.Query{
		Name: "fip", Tag: "jazz", CountryCode: "FR", Language: "french", Codec: "AAC", Order: directory.OrderClicks,
		Limit: 50, Offset: 100, Reverse: true,
	}, asked.Query("fip", 100, 50))

	for kind, want := range map[Picker]string{
		PickTag: "jazz", PickCountry: "FR", PickLanguage: "french", PickCodec: "AAC", PickSort: clickedCopy, 0: "",
	} {
		assert.Equal(t, want, asked.Value(kind))
	}

	assert.Equal(t, anyCopy, Filters{sort: sortPopular}.Value(PickTag))
}

// TestBrowseChoiceShows covers the choice a picker's menu opens on:
//   - any for a filter left unset.
//   - the value in use.
//   - never a row that says a list is loading.
func TestBrowseChoiceShows(t *testing.T) {
	t.Parallel()

	assert.True(t, anyChoice().shows(anyCopy))
	assert.True(t, Choice{Name: "France", Value: "FR"}.shows("FR"))
	assert.False(t, Choice{Name: "France", Value: "FR"}.shows(anyCopy))
	assert.False(t, Choice{Name: listLoadingCopy, Value: "", Note: true}.shows(anyCopy))
}
