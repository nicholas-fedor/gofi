// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
)

// Directory is a radio-browser directory that lists its stations from memory, a page at a time.
// It records the queries it is asked.
type Directory struct {
	// Err fails Search when set.
	Err error
	// ListErr fails Tags, Countries and Languages when set.
	ListErr error
	// Found are the stations every search finds.
	Found []directory.Station
	// TagList is what Tags returns.
	TagList []directory.Count
	// CountryList is what Countries returns.
	CountryList []directory.Count
	// LanguageList is what Languages returns.
	LanguageList []directory.Count
	// queries records each query, in order.
	queries []directory.Query
	// lists counts the list requests.
	lists int
	// mu guards the records.
	mu sync.Mutex
}

// Noter records the stations it is told were played from Browse.
type Noter struct {
	// notes records each note, as url=id.
	notes []string
	// mu guards notes.
	mu sync.Mutex
}

// browseRow is a station as the Browse board lists it.
type browseRow struct {
	// name is the station's name.
	name string
	// codec is its codec, as the directory names it.
	codec string
	// country is its country code.
	country string
	// tags are its tags, joined by commas.
	tags string
	// kbps is its bitrate.
	kbps int
	// votes counts its votes.
	votes int
	// hls reports whether its stream is sent over HLS.
	hls bool
}

// The Browse boards' query.
const (
	// BrowseTotal is how many stations the Browse board's query found.
	BrowseTotal = 250
	// BrowseCursor is the station the Browse board highlights, NTS Radio 1.
	BrowseCursor = 10
	// BrowseTag is the tag the Browse boards filter by.
	BrowseTag = "eclectic"
)

// NewDirectory returns a directory that finds found and lists no tags, countries or languages.
//
// Parameters:
//   - found: the stations every search finds.
//
// Returns:
//   - *Directory: the directory.
func NewDirectory(found []directory.Station) *Directory {
	return &Directory{
		Err: nil, ListErr: nil, Found: found, TagList: nil, CountryList: nil, LanguageList: nil, queries: nil,
		lists: 0, mu: sync.Mutex{},
	}
}

// NewNoter returns a [Noter] that has recorded nothing.
//
// Returns:
//   - *Noter: the empty [Noter].
func NewNoter() *Noter {
	return &Noter{notes: nil, mu: sync.Mutex{}}
}

// BrowseStations returns the stations the Browse board lists for the eclectic tag, most votes
// first, followed by stations of no board of their own up to [BrowseTotal].
//
// Returns:
//   - []directory.Station: the stations.
//
//nolint:mnd // The bitrates and votes are the board's data.
func BrowseStations() []directory.Station {
	paradise := "california,eclectic,free,internet,non-commercial,paradise,radio"
	rock := "california,alternative,eclectic,rock,free,internet,non-commercial"
	mellow := "california,alternative,eclectic,mellow,free,internet,non-commercial"
	world := "california,eclectic,world music,free,internet,non-commercial"
	nts := "community radio,dj sets,eclectic,freeform"
	greek := "ballads,eclectic,greek"

	rows := []browseRow{
		{"Radio Paradise Main Mix (EU) 320k AAC", codecAAC, "US", paradise, 320, 319146, false},
		{"Radio Paradise Rock Mix 320k AAC", codecAAC, "US", rock, 320, 15441, false},
		{"Radio Paradise Mellow Mix 320k AAC", codecAAC, "US", mellow, 320, 7974, false},
		{"Radio Paradise Main Mix 128 AAC", codecAAC, "US", paradise, 128, 6626, false},
		{"Ellinikos 93.2", codecMP3, "GR", greek, 128, 6203, false},
		{
			"BBC Radio 6 Music", "UNKNOWN", "GB",
			"alternative,blues,dance,eclectic,electronic,experimental,funk,grime,hip hop,house", 0, 3361, true,
		},
		{"Radio Paradise Rock Mix FLAC", codecOGG, "US", rock, 1441, 2920, false},
		{"SomaFM Sonic Universe (128k MP3)", codecMP3, "US", "avant-garde,eclectic,jazz", 128, 2537, false},
		{"Radio Paradise Mellow Mix FLAC", codecOGG, "US", mellow, 1441, 2376, false},
		{"Radio Paradise Main Mix (EU) 64k AAC", codecAAC, "US", paradise, 64, 1868, false},
		{"NTS Radio 1", codecMP3, "GB", nts, 256, 1850, false},
		{"Radio Paradise Main Mix FLAC", codecOGG, "US", paradise, 1441, 1737, false},
		{"Radio Paradise World/Etc Mix 320k AAC", codecAAC, "US", world, 320, 1511, false},
		{"Radio Paradise Main Mix (EU) FLAC+meta", codecOGG, "US", paradise, 1442, 1361, false},
		{"NTS Radio 2", codecMP3, "GB", nts, 256, 1359, false},
		{"Talk Radio Europe", codecMP3, "ES", "eclectic,news,sport,talk", 128, 1293, false},
		{"FIP (no pub)", "UNKNOWN", "FR", "eclectic,m3u8,public radio,radio france", 0, 1228, true},
		{"Le Bon Mix HiFi Flac 1411 Kbps", codecOGG, "FR", "eclectic,electro,jazz,pop,rock,world", 0, 1168, false},
		{"Radio Paradise Mellow Mix 64k AAC", codecAAC, "US", mellow, 64, 1063, false},
		{"Radio Paradise World/Etc Mix FLAC", codecOGG, "US", world, 1441, 999, false},
		{"Mousikos 98.6", "AAC+", "GR", greek, 160, 933, false},
		{"Radio Paradise Rock Mix FLAC+meta", codecOGG, "US", rock, 1442, 906, false},
	}

	found := make([]directory.Station, 0, BrowseTotal)

	for i, row := range rows {
		rawURL := "https://radio.example/" + strings.ReplaceAll(row.name, " ", "-")

		found = append(found, browseStation(i, row.name, rawURL, &row))
	}

	for i := len(found); i < BrowseTotal; i++ {
		row := browseRow{
			name: fmt.Sprintf("Eclectic %d", i), codec: codecMP3, country: "US", tags: BrowseTag, kbps: 128,
			votes: BrowseTotal - i, hls: false,
		}

		found = append(found, browseStation(i, row.name, fmt.Sprintf("https://radio.example/eclectic-%d", i), &row))
	}

	return found
}

// Asked returns the queries the directory was asked, in order.
//
// Returns:
//   - []directory.Query: the queries.
func (f *Directory) Asked() []directory.Query {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]directory.Query(nil), f.queries...)
}

// Countries returns CountryList, or ListErr.
//
// Returns:
//   - []directory.Count: CountryList.
//   - error: ListErr.
func (f *Directory) Countries(context.Context) ([]directory.Count, error) {
	return f.list(f.CountryList)
}

// Languages returns LanguageList, or ListErr.
//
// Returns:
//   - []directory.Count: LanguageList.
//   - error: ListErr.
func (f *Directory) Languages(context.Context) ([]directory.Count, error) {
	return f.list(f.LanguageList)
}

// Lists returns how many tag, country and language lists the directory was asked for.
//
// Returns:
//   - int: the count.
func (f *Directory) Lists() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.lists
}

// Search records the query and returns its page of Found, or Err.
//
// Parameters:
//   - query: the query, whose offset and limit pick the page.
//
// Returns:
//   - []directory.Station: the page.
//   - error: Err.
func (f *Directory) Search(_ context.Context, query *directory.Query) ([]directory.Station, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.queries = append(f.queries, *query)

	if f.Err != nil {
		return nil, f.Err
	}

	first := min(query.Offset, len(f.Found))
	last := min(first+query.Limit, len(f.Found))

	return append([]directory.Station(nil), f.Found[first:last]...), nil
}

// Tags returns TagList, or ListErr.
//
// Returns:
//   - []directory.Count: TagList.
//   - error: ListErr.
func (f *Directory) Tags(context.Context) ([]directory.Count, error) {
	return f.list(f.TagList)
}

// list counts a list request and returns counts, or ListErr.
//
// Parameters:
//   - counts: the list.
//
// Returns:
//   - []directory.Count: counts.
//   - error: ListErr.
func (f *Directory) list(counts []directory.Count) ([]directory.Count, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.lists++

	if f.ListErr != nil {
		return nil, f.ListErr
	}

	return counts, nil
}

// Note records the note.
//
// Parameters:
//   - rawURL: the stream URL played.
//   - id: the station's radio-browser.info ID.
func (f *Noter) Note(rawURL, id string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.notes = append(f.notes, rawURL+"="+id)
}

// Notes returns the notes in order, each as url=id.
//
// Returns:
//   - []string: the notes.
func (f *Noter) Notes() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]string(nil), f.notes...)
}

// browseStation returns one station of the Browse board's listing.
//
// Parameters:
//   - index: its place in the listing, which numbers its UUID.
//   - name: its name.
//   - rawURL: its stream URL.
//   - row: its codec, country, tags, bitrate, votes and whether it streams over HLS.
//
// Returns:
//   - directory.Station: the station, as the directory lists it.
func browseStation(index int, name, rawURL string, row *browseRow) directory.Station {
	return directory.Station{
		UUID: fmt.Sprintf("00000000-0000-4000-8000-%012d", index), Name: name, URL: rawURL, ResolvedURL: "",
		Homepage: "", Favicon: "", CountryCode: row.country, Codec: row.codec, Tags: strings.Split(row.tags, ","),
		Languages: nil, Bitrate: row.kbps, Votes: row.votes, ClickCount: 0, HLS: row.hls, LastCheckOK: true,
	}
}
