// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package directorytest

import (
	"cmp"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// count is a tag, country or language with its station count, as radio-browser sends it.
type count struct {
	// name is the tag, country or language.
	name string
	// code is a country's code, or "".
	code string
	// stations counts the working stations.
	stations int
}

// search answers a station search, as radio-browser's advanced search does: each text criterion
// matches a part of the station's value, ignoring case, and the country code matches whole.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Fake) search(resp http.ResponseWriter, req *http.Request) {
	query := req.URL.Query()

	found := slices.DeleteFunc(f.listed(query), func(station Station) bool { return !matches(&station, query) })

	slices.SortStableFunc(found, func(first, second Station) int {
		switch query.Get("order") {
		case "votes":
			return cmp.Compare(first.Votes, second.Votes)
		case "clickcount":
			return cmp.Compare(first.Clicks, second.Clicks)
		default:
			return strings.Compare(strings.ToLower(first.Name), strings.ToLower(second.Name))
		}
	})

	if query.Get("reverse") == "true" {
		slices.Reverse(found)
	}

	writeStations(resp, page(found, query))
}

// top answers a top list: the stations with the most of by, most first.
//
// Parameters:
//   - by: what ranks the stations, such as their votes.
//
// Returns:
//   - [http.HandlerFunc]: the handler.
func (f *Fake) top(by func(station *Station) int) http.HandlerFunc {
	return func(resp http.ResponseWriter, req *http.Request) {
		found := f.listed(req.URL.Query())

		slices.SortStableFunc(found, func(first, second Station) int { return cmp.Compare(by(&second), by(&first)) })

		writeStations(resp, page(found, req.URL.Query()))
	}
}

// counts answers a list of tags, countries or languages, most stations first when asked, with
// the counts as strings, as radio-browser's documentation shows them.
//
// Parameters:
//   - of: lists the tags, countries or languages of the stations, with their counts.
//
// Returns:
//   - [http.HandlerFunc]: the handler.
func (f *Fake) counts(of func(stations []Station) []count) http.HandlerFunc {
	return func(resp http.ResponseWriter, req *http.Request) {
		query := req.URL.Query()
		found := of(f.listed(query))

		if query.Get("order") == "stationcount" {
			slices.SortStableFunc(found, func(first, second count) int {
				return cmp.Compare(first.stations, second.stations)
			})
		}

		if query.Get("reverse") == "true" {
			slices.Reverse(found)
		}

		limit, err := strconv.Atoi(query.Get("limit"))
		if err == nil && limit < len(found) {
			found = found[:limit]
		}

		wire := make([]map[string]any, 0, len(found))
		for _, entry := range found {
			item := map[string]any{"name": entry.name, "stationcount": strconv.Itoa(entry.stations)}
			if entry.code != "" {
				item["iso_3166_1"] = entry.code
			}

			wire = append(wire, item)
		}

		writeJSON(resp, wire)
	}
}

// listed returns the stations, without the broken ones when query hides them.
//
// Parameters:
//   - query: the request's query.
//
// Returns:
//   - []Station: a copy of the stations.
func (f *Fake) listed(query url.Values) []Station {
	return slices.DeleteFunc(slices.Clone(f.stations), func(station Station) bool {
		return station.Broken && query.Get("hidebroken") == "true"
	})
}

// matches reports whether a station matches every criterion of a search.
//
// Parameters:
//   - station: the station.
//   - query: the search's query.
//
// Returns:
//   - bool: whether the station matches.
func matches(station *Station, query url.Values) bool {
	minimum, _ := strconv.Atoi(query.Get("bitrateMin")) //nolint:errcheck // A bad minimum is none.
	code := query.Get("countrycode")

	return contains(station.Name, query.Get("name")) && contains(station.Tags, query.Get("tag")) &&
		contains(station.Country, query.Get("country")) && contains(station.Language, query.Get("language")) &&
		contains(station.Codec, query.Get("codec")) && station.Bitrate >= minimum &&
		(code == "" || strings.EqualFold(station.CountryCode, code))
}

// tagsOf counts the stations of each tag, by name.
//
// Parameters:
//   - stations: the stations.
//
// Returns:
//   - []count: the tags.
func tagsOf(stations []Station) []count {
	return tally(stations, func(station *Station) []string { return strings.Split(station.Tags, ",") }, nil)
}

// countriesOf counts the stations of each country, by name.
//
// Parameters:
//   - stations: the stations.
//
// Returns:
//   - []count: the countries, each with its code.
func countriesOf(stations []Station) []count {
	codes := map[string]string{}
	for _, station := range stations {
		codes[station.Country] = station.CountryCode
	}

	return tally(stations, func(station *Station) []string { return []string{station.Country} }, codes)
}

// languagesOf counts the stations of each language, by name.
//
// Parameters:
//   - stations: the stations.
//
// Returns:
//   - []count: the languages.
func languagesOf(stations []Station) []count {
	return tally(stations, func(station *Station) []string { return strings.Split(station.Language, ",") }, nil)
}

// tally counts the stations of each name, sorted by name.
//
// Parameters:
//   - stations: the stations.
//   - names: the names of a station.
//   - codes: the code of each name, or nil.
//
// Returns:
//   - []count: the names, with their counts and codes.
func tally(stations []Station, names func(station *Station) []string, codes map[string]string) []count {
	counted := map[string]int{}

	for i := range stations {
		for _, name := range names(&stations[i]) {
			if name != "" {
				counted[name]++
			}
		}
	}

	found := make([]count, 0, len(counted))
	for name, stations := range counted {
		found = append(found, count{name: name, code: codes[name], stations: stations})
	}

	slices.SortFunc(found, func(first, second count) int { return strings.Compare(first.name, second.name) })

	return found
}

// page returns the stations the query's offset and limit select.
//
// Parameters:
//   - stations: the stations, in order.
//   - query: the request's query.
//
// Returns:
//   - []Station: the page.
func page(stations []Station, query url.Values) []Station {
	offset, _ := strconv.Atoi(query.Get("offset")) //nolint:errcheck // A bad offset is none.

	stations = stations[min(max(offset, 0), len(stations)):]

	limit, err := strconv.Atoi(query.Get("limit"))
	if err == nil && limit >= 0 && limit < len(stations) {
		stations = stations[:limit]
	}

	return stations
}

// writeStations writes stations as radio-browser does, with numbers as numbers and the flags as
// 0 or 1.
//
// Parameters:
//   - resp: the response.
//   - stations: the stations.
func writeStations(resp http.ResponseWriter, stations []Station) {
	flags := map[bool]int{false: 0, true: 1}
	wire := make([]map[string]any, 0, len(stations))

	for _, station := range stations {
		wire = append(wire, map[string]any{
			"changeuuid": station.UUID, "stationuuid": station.UUID, "name": station.Name, "url": station.URL,
			"url_resolved": station.ResolvedURL, "homepage": station.Homepage, "favicon": "", "tags": station.Tags,
			"country": station.Country, "countrycode": station.CountryCode, "language": station.Language,
			"codec": station.Codec, "bitrate": station.Bitrate, "hls": flags[station.HLS],
			"lastcheckok": flags[!station.Broken], "votes": station.Votes, "clickcount": station.Clicks,
		})
	}

	writeJSON(resp, wire)
}

// contains reports whether value holds part, ignoring case. An empty part is in every value.
//
// Parameters:
//   - value: the station's value.
//   - part: the criterion.
//
// Returns:
//   - bool: whether the value matches.
func contains(value, part string) bool {
	return strings.Contains(strings.ToLower(value), strings.ToLower(part))
}
