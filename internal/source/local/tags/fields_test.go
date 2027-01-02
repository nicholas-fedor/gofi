// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TestFieldsTags covers the fields of a track. The space around a text goes, except for lyrics, and a date
// counts before a year.
func TestFieldsTags(t *testing.T) {
	t.Parallel()

	found := fields{
		fieldTitle: " Title ", fieldArtist: "Artist", fieldAlbum: "Album", fieldAlbumArtist: "Various", fieldGenre: "Dub",
		fieldLyrics: " line\n", fieldTrack: "3/11", fieldDisc: "2", fieldDate: "1998-04-20", fieldYear: "2001",
		fieldTitleSort: " T ", fieldArtistSort: "A", fieldAlbumSort: "B", fieldAlbumArtistSort: "V", tagTrackPeak: "0.5",
	}

	assert.Equal(t, Tags{
		SortNames: catalog.SortNames{Title: "T", Artist: "A", Album: "B", AlbumArtist: "V"},
		Title:     "Title", Artist: "Artist", Album: "Album", AlbumArtist: "Various", Genre: "Dub", Lyrics: " line\n",
		Gain: audio.Gain{TrackPeak: 0.5, TrackPeakKnown: true}, Track: 3, Disc: 2, Year: 1998,
	}, found.tags())
	assert.Equal(t, Tags{Year: 2001}, fields{fieldYear: "2001"}.tags())
	assert.Equal(t, Tags{}, fields{}.tags())
	assert.Equal(t, Tags{Title: "x", Gain: audio.Gain{TrackGain: -7.1, TrackGainKnown: true}, Track: 3},
		fields{fieldTitle: "x\x00", tagTrackGain: "-7.10 dB\x00", fieldTrack: "3\x00"}.tags())
}

// TestFieldsAdd covers a field given twice, whose first text that is not empty counts.
func TestFieldsAdd(t *testing.T) {
	t.Parallel()

	found := make(fields)

	found.add(fieldTitle, "")
	assert.Empty(t, found)

	found.add(fieldTitle, "First")
	found.add(fieldTitle, "Second")
	assert.Equal(t, fields{fieldTitle: "First"}, found)
}

// TestLeadingNumber covers reading the number before an optional "/total" in track and disc
// tag values. It covers "n/total" forms, padding, and negative numbers.
func TestLeadingNumber(t *testing.T) {
	t.Parallel()

	for text, want := range map[string]int{
		"3": 3, "3/11": 3, " 07 / 9": 7, "/11": 0, "x": 0, "-2": 0, "": 0,
	} {
		t.Run(strconv.Quote(text), func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, want, leadingNumber(text))
		})
	}
}

// TestYear covers the years of dates in the forms that files have.
func TestYear(t *testing.T) {
	t.Parallel()

	for date, want := range map[string]int{
		"1998": 1998, "1998-04-20": 1998, "1998-04-20T00:00:00Z": 1998, "19980420": 1998, "2004-05": 2004,
		"": 0, "98": 0, "20/04/1998": 0, "-199": 0, "none": 0,
	} {
		t.Run(strconv.Quote(date), func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, want, year(date))
		})
	}
}
