// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package directory

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// Fuzz limits.
const (
	// maxFuzzBody is the largest answer the fuzz targets read, which holds every seed and keeps
	// each run fast.
	maxFuzzBody = 1 << 16
	// maxCleanText is the most bytes of text that radio.CleanText keeps.
	maxCleanText = 200
)

// FuzzDecodeStations feeds arbitrary bytes to the answer decoder as a station list, as any
// directory server can send. It turns the answer into stations as the client does. It checks
// that a failure moves on to the next server. It checks that every station kept has:
//   - a normal UUID.
//   - a name, codec, tags and languages safe to show.
//   - at most 20 tags and 20 languages, without blanks or repeats.
//   - a bitrate from 0 to 100,000 kbps.
//   - no negative votes or clicks.
//
// The seed corpus holds:
//   - the station list of the unit tests, with escapes, repeated tags and numbers in every form.
//   - a station with thirty tags.
//   - a station without a valid UUID.
//   - answers that are not lists.
func FuzzDecodeStations(f *testing.F) {
	tags := make([]string, 0, 30)
	for i := range 30 {
		tags = append(tags, "tag"+strings.Repeat("x", i))
	}

	for _, seed := range []string{
		`[{"stationuuid": "960E57C5-0601-11E8-AE97-52543BE04C81", "name": "Groove\u001b[2J  Salad\n",
		 "tags": "Ambient, ambient,,chill\u0007out", "countrycode": "us", "codec": "MP3",
		 "bitrate": 1000000, "votes": -2, "clickcount": "12", "hls": "1", "lastcheckok": true,
		 "language": "english,English"},
		{"stationuuid": "nope", "name": "No UUID"},
		{"stationuuid": "56f6bfc1-0b2c-4c7f-a7b4-1d6b2a0c3e01", "tags": "` + strings.Join(tags, ",") + `"}]`,
		`[{"stationuuid": " 56F6BFC1-0B2C-4C7F-A7B4-1D6B2A0C3E01 ", "name": "` + "\xe9t\xe9" + `",` +
			`"bitrate": "-5", "votes": null, "clickcount": false, "hls": 2}]`,
		`[{"stationuuid": "56f6bfc1-0b2c-4c7f-a7b4-1d6b2a0c3e01", "bitrate": 1.5}]`,
		`[]`,
		`{}`,
		`null`,
	} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > maxFuzzBody {
			return
		}

		var wire []wireStation

		err := decode("https://de1.api.radio-browser.info", bytes.NewReader(data), &wire)
		if err != nil {
			if _, retry := errors.AsType[*retryError](err); !retry {
				t.Fatalf("failed without a retry error: %v", err)
			}

			return
		}

		for _, station := range stationsOf(wire) {
			checkStation(t, &station)
		}
	})
}

// FuzzDecodeCounts feeds arbitrary bytes to the answer decoder as a list of tags, countries or
// languages with their station counts, as any directory server can send. It checks that a
// failure moves on to the next server. It checks that every entry has a name safe to show, a code
// without control characters and a station count of at least 0.
//
// The seed corpus holds the tag, country and language lists of the unit tests, with counts as
// numbers and strings, and a language whose code is null.
func FuzzDecodeCounts(f *testing.F) {
	for _, seed := range []string{
		`[{"name": "jazz", "stationcount": 3}, {"name": "", "stationcount": 9},
			{"name": "dead", "stationcount": "0"}]`,
		`[{"name": "France", "iso_3166_1": "fr", "stationcount": "1234"},
			{"name": "french", "iso_639": "FR", "stationcount": 900}]`,
		`[{"name": "none", "iso_639": null, "stationcount": -7}, {"name": "` + "\x1b]0;x\a" + `"}]`,
	} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > maxFuzzBody {
			return
		}

		var wire []wireCount

		err := decode("https://de1.api.radio-browser.info", bytes.NewReader(data), &wire)
		if err != nil {
			if _, retry := errors.AsType[*retryError](err); !retry {
				t.Fatalf("failed without a retry error: %v", err)
			}

			return
		}

		for i := range wire {
			count := wire[i].count()

			checkText(t, count.Name)

			if count.Stations < 0 || strings.ContainsFunc(count.Code, unicode.IsControl) {
				t.Fatalf("kept the entry %+v", count)
			}
		}
	})
}

// checkStation fails the test for a station that breaks what turning a station as radio-browser
// sends it into a [Station] promises. Its UUID must be valid and in its normal form, its numbers
// in range, and its text safe to show and store.
//
// Parameters:
//   - t: the test.
//   - station: the station.
func checkStation(t *testing.T, station *Station) {
	t.Helper()

	if id, ok := normalID(station.UUID); !ok || id != station.UUID {
		t.Fatalf("kept the UUID %q", station.UUID)
	}

	if station.Bitrate < 0 || station.Bitrate > maxKbps || station.Votes < 0 || station.ClickCount < 0 {
		t.Fatalf("kept the numbers of %+v", station)
	}

	if strings.ContainsFunc(station.CountryCode, unicode.IsControl) {
		t.Fatalf("kept the country code %q", station.CountryCode)
	}

	checkText(t, station.Name)
	checkText(t, station.Codec)
	checkList(t, station.Tags)
	checkList(t, station.Languages)
}

// checkList fails the test for a list of tags or languages that holds any of these:
//   - more than 20 items.
//   - a blank item.
//   - an item that repeats another but for case.
//   - an item not safe to show.
//
// Parameters:
//   - t: the test.
//   - items: the list.
func checkList(t *testing.T, items []string) {
	t.Helper()

	if len(items) > maxTags {
		t.Fatalf("kept %d items", len(items))
	}

	for i, item := range items {
		if item == "" || containsFold(items[:i], item) {
			t.Fatalf("kept the item %q in %q", item, items)
		}

		checkText(t, item)
	}
}

// checkText fails the test for text that radio.CleanText would not let through:
//   - text that is not valid UTF-8.
//   - text that holds a control character or edge spaces.
//   - text that passes 200 bytes.
//
// Parameters:
//   - t: the test.
//   - text: the text.
func checkText(t *testing.T, text string) {
	t.Helper()

	if len(text) > maxCleanText || !utf8.ValidString(text) || strings.ContainsFunc(text, unicode.IsControl) ||
		strings.TrimSpace(text) != text {
		t.Fatalf("kept the text %q", text)
	}
}
