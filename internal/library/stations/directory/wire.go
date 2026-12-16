// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package directory

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/format"
)

// wireStation is a station as radio-browser sends it.
type wireStation struct {
	// UUID identifies the station across the servers.
	UUID string `json:"stationuuid"` //nolint:tagliatelle // The radio-browser wire format names it so.
	// Name is the station's name.
	Name string `json:"name"`
	// URL is the stream URL the station was added with.
	URL string `json:"url"`
	// ResolvedURL is the stream URL with playlists and redirects followed.
	ResolvedURL string `json:"url_resolved"` //nolint:tagliatelle // The radio-browser wire format names it so.
	// Homepage is the station's web site.
	Homepage string `json:"homepage"`
	// Favicon is the station's icon.
	Favicon string `json:"favicon"`
	// Tags lists the station's tags, split by commas.
	Tags string `json:"tags"`
	// CountryCode is the station's ISO 3166-1 country code.
	CountryCode string `json:"countrycode"` //nolint:tagliatelle // The radio-browser wire format names it so.
	// Language lists the languages the station speaks, split by commas.
	Language string `json:"language"`
	// Codec is the stream's codec at the last check, such as MP3.
	Codec string `json:"codec"`
	// Bitrate is the stream's bitrate in kbps at the last check.
	Bitrate flexInt `json:"bitrate"`
	// HLS is 1 for a stream sent over HLS.
	HLS flexInt `json:"hls"`
	// LastCheckOK is 1 when the stream worked at the last check.
	LastCheckOK flexInt `json:"lastcheckok"` //nolint:tagliatelle // The radio-browser wire format names it so.
	// Votes counts the station's votes.
	Votes flexInt `json:"votes"`
	// ClickCount counts the plays of the last day.
	ClickCount flexInt `json:"clickcount"` //nolint:tagliatelle // The radio-browser wire format names it so.
}

// wireCount is a tag, country or language as radio-browser sends it, with its station count.
type wireCount struct {
	// Language is a language's ISO 639 code, or null.
	Language *string `json:"iso_639"` //nolint:tagliatelle // The radio-browser wire format names it so.
	// Name is the tag, the country's name or the language.
	Name string `json:"name"`
	// Country is a country's ISO 3166-1 code.
	Country string `json:"iso_3166_1"` //nolint:tagliatelle // The radio-browser wire format names it so.
	// Stations counts the stations.
	Stations flexInt `json:"stationcount"` //nolint:tagliatelle // The radio-browser wire format names it so.
}

// flexInt is a number radio-browser sends. Its documentation shows a station's numbers as JSON
// numbers and the lists' station counts as strings that hold one. A boolean reads as 1 or 0, and
// null as 0, so a server that sends either still reads.
type flexInt int

// Limits on what the directory sends.
const (
	// maxTags is the most tags and languages kept of one station.
	maxTags = 20
	// maxKbps is the highest bitrate taken as real.
	maxKbps = 100_000
	// maxText is the most bytes kept of a name, a code, a codec or a list item the directory
	// sends.
	maxText = 200
)

// UnmarshalJSON reads the number in any of its forms.
//
// Parameters:
//   - data: the JSON value.
//
// Returns:
//   - error: a value that is not a whole number, a boolean or null.
func (n *flexInt) UnmarshalJSON(data []byte) error {
	text := string(bytes.TrimSpace(data))

	switch text {
	case "null", `""`, "false":
		*n = 0

		return nil
	case trueText:
		*n = 1

		return nil
	default:
	}

	if strings.HasPrefix(text, `"`) {
		var quoted string

		err := json.Unmarshal(data, &quoted)
		if err != nil {
			return fmt.Errorf("read number: %w", err)
		}

		text = strings.TrimSpace(quoted)
	}

	value, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return fmt.Errorf("read number: %w", err)
	}

	*n = flexInt(value)

	return nil
}

// station turns a station as radio-browser sends it into a [Station], with its text made safe
// to show and store.
//
// Returns:
//   - Station: the station.
//   - bool: false for a station without a valid UUID, which gofi cannot ask for again.
func (w *wireStation) station() (Station, bool) {
	id, ok := normalID(w.UUID)
	if !ok {
		return Station{}, false
	}

	bitrate := int(w.Bitrate)
	if bitrate < 0 || bitrate > maxKbps {
		bitrate = 0
	}

	return Station{
		UUID: id, Name: format.CleanText(w.Name, maxText), URL: strings.TrimSpace(w.URL),
		ResolvedURL: strings.TrimSpace(w.ResolvedURL), Homepage: strings.TrimSpace(w.Homepage),
		Favicon: strings.TrimSpace(w.Favicon), CountryCode: strings.ToUpper(format.CleanText(w.CountryCode, maxText)),
		Codec: format.CleanText(w.Codec, maxText), Tags: splitList(w.Tags), Languages: splitList(w.Language),
		Bitrate: bitrate, Votes: max(int(w.Votes), 0), ClickCount: max(int(w.ClickCount), 0),
		HLS: w.HLS != 0, LastCheckOK: w.LastCheckOK != 0,
	}, true
}

// count turns a tag, country or language as radio-browser sends it into a [Count]. A country's
// code is in upper case, such as FR, and a language's in lower case, such as fr.
//
// Returns:
//   - Count: the entry, with its text made safe to show.
func (w *wireCount) count() Count {
	code := strings.ToUpper(format.CleanText(w.Country, maxText))
	if code == "" && w.Language != nil {
		code = strings.ToLower(format.CleanText(*w.Language, maxText))
	}

	return Count{Name: format.CleanText(w.Name, maxText), Code: code, Stations: max(int(w.Stations), 0)}
}

// stationsOf turns the stations as radio-browser sends them into [Station] values, leaving out
// those without a valid UUID.
//
// Parameters:
//   - wire: the stations as sent.
//
// Returns:
//   - []Station: the stations, in order.
func stationsOf(wire []wireStation) []Station {
	found := make([]Station, 0, len(wire))

	for i := range wire {
		if station, ok := wire[i].station(); ok {
			found = append(found, station)
		}
	}

	return found
}

// splitList splits a list radio-browser joins with commas, such as a station's tags, into its
// items. The items are made safe to show. Empty items and repeats are left out, and at most 20
// items are kept.
//
// Parameters:
//   - joined: the list, such as jazz,smooth jazz,lounge.
//
// Returns:
//   - []string: the items, in order, or nil for none.
func splitList(joined string) []string {
	var items []string

	for raw := range strings.SplitSeq(joined, ",") {
		item := format.CleanText(raw, maxText)
		if item == "" || containsFold(items, item) {
			continue
		}

		items = append(items, item)
		if len(items) == maxTags {
			break
		}
	}

	return items
}

// containsFold reports whether items holds item, ignoring case.
//
// Parameters:
//   - items: the items.
//   - item: the item to look for.
//
// Returns:
//   - bool: whether items holds it.
func containsFold(items []string, item string) bool {
	for _, have := range items {
		if strings.EqualFold(have, item) {
			return true
		}
	}

	return false
}
