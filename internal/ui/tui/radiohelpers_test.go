// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/sources/radio/browser"
)

// fakeEditor is a station editor that records what it is asked and answers from memory.
type fakeEditor struct {
	// addErr fails AddStation when set.
	addErr error
	// updateErr fails UpdateStation when set.
	updateErr error
	// removeErr fails RemoveStation when set.
	removeErr error
	// readErr fails ReadPlaylist when set.
	readErr error
	// importErr fails ImportStations when set.
	importErr error
	// playlist is what ReadPlaylist returns.
	playlist []stations.Entry
	// added records each station added, as name=url.
	added []string
	// details records the details of each station added, in order.
	details []stations.Details
	// updates records each update, in order.
	updates []editorUpdate
	// removed records the name of each station removed.
	removed []string
	// reads records the path of each read.
	reads []string
	// imported records the entries of each import.
	imported [][]stations.Entry
	// mu guards the records.
	mu sync.Mutex
}

// editorUpdate is one update a fakeEditor was asked for.
type editorUpdate struct {
	// was is the station's name before the update.
	was string
	// change is the update.
	change stations.Change
}

// fakeDirectory is a radio-browser directory that lists its stations from memory, a page at a
// time, and records the queries it is asked.
type fakeDirectory struct {
	// err fails Search when set.
	err error
	// listErr fails Tags, Countries and Languages when set.
	listErr error
	// found are the stations every search finds.
	found []browser.Station
	// tags is what Tags returns.
	tags []browser.Count
	// countries is what Countries returns.
	countries []browser.Count
	// languages is what Languages returns.
	languages []browser.Count
	// queries records each query, in order.
	queries []browser.Query
	// lists counts the list requests.
	lists int
	// mu guards the records.
	mu sync.Mutex
}

// fakeNoter records the stations it is told were played from Browse.
type fakeNoter struct {
	// notes records each note, as url=id.
	notes []string
	// mu guards notes.
	mu sync.Mutex
}

// The fakes stand in for the station admin, radio-browser.info and the picks.
var (
	_ StationEditor    = (*fakeEditor)(nil)
	_ StationDirectory = (*fakeDirectory)(nil)
	_ ClickNoter       = (*fakeNoter)(nil)
)

// newFakeEditor returns an editor that refuses nothing and reads an empty playlist.
//
// Returns:
//   - *fakeEditor: the editor.
func newFakeEditor() *fakeEditor {
	return &fakeEditor{}
}

// AddStation records the station and returns addErr.
func (f *fakeEditor) AddStation(_ context.Context, name, rawURL string, details stations.Details) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.added = append(f.added, name+"="+rawURL)
	f.details = append(f.details, details)

	return f.addErr
}

// UpdateStation records the update and returns updateErr.
func (f *fakeEditor) UpdateStation(_ context.Context, name string, change stations.Change) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.updates = append(f.updates, editorUpdate{was: name, change: change})

	return f.updateErr
}

// RemoveStation records the removal and returns removeErr.
func (f *fakeEditor) RemoveStation(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.removed = append(f.removed, name)

	return f.removeErr
}

// ReadPlaylist records the path and returns playlist, or readErr.
func (f *fakeEditor) ReadPlaylist(_ context.Context, path string) ([]stations.Entry, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.reads = append(f.reads, path)

	if f.readErr != nil {
		return nil, f.readErr
	}

	return f.playlist, nil
}

// ImportStations records the entries and counts them all added, or returns importErr.
func (f *fakeEditor) ImportStations(_ context.Context, entries []stations.Entry) (stations.Tally, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.imported = append(f.imported, entries)

	if f.importErr != nil {
		return stations.Tally{}, f.importErr
	}

	return stations.Tally{Added: len(entries), Skipped: 0}, nil
}

// Search records the query and returns its page of found, or err.
func (f *fakeDirectory) Search(_ context.Context, query *browser.Query) ([]browser.Station, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.queries = append(f.queries, *query)

	if f.err != nil {
		return nil, f.err
	}

	first := min(query.Offset, len(f.found))
	last := min(first+query.Limit, len(f.found))

	return append([]browser.Station(nil), f.found[first:last]...), nil
}

// Tags returns tags, or listErr.
func (f *fakeDirectory) Tags(context.Context) ([]browser.Count, error) {
	return f.list(f.tags)
}

// Countries returns countries, or listErr.
func (f *fakeDirectory) Countries(context.Context) ([]browser.Count, error) {
	return f.list(f.countries)
}

// Languages returns languages, or listErr.
func (f *fakeDirectory) Languages(context.Context) ([]browser.Count, error) {
	return f.list(f.languages)
}

// list counts a list request and returns counts, or listErr.
func (f *fakeDirectory) list(counts []browser.Count) ([]browser.Count, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.lists++

	if f.listErr != nil {
		return nil, f.listErr
	}

	return counts, nil
}

// asked returns the queries the directory was asked, in order.
func (f *fakeDirectory) asked() []browser.Query {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]browser.Query(nil), f.queries...)
}

// Note records the note.
func (f *fakeNoter) Note(rawURL, id string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.notes = append(f.notes, rawURL+"="+id)
}

// browseBoardTotal is how many stations the Browse board's query found.
const browseBoardTotal = 250

// browseBoardStations returns the stations the Browse board lists for the eclectic tag, most
// votes first, followed by stations of no board of their own up to browseBoardTotal.
//
// Returns:
//   - []browser.Station: the stations.
func browseBoardStations() []browser.Station {
	paradise := "california,eclectic,free,internet,non-commercial,paradise,radio"
	rock := "california,alternative,eclectic,rock,free,internet,non-commercial"
	mellow := "california,alternative,eclectic,mellow,free,internet,non-commercial"
	world := "california,eclectic,world music,free,internet,non-commercial"
	nts := "community radio,dj sets,eclectic,freeform"
	greek := "ballads,eclectic,greek"

	// rows lists the board's stations: the name, codec, bitrate, country, tags, votes, and
	// whether the stream is sent over HLS.
	rows := []struct {
		name, codec, country, tags string
		kbps, votes                int
		hls                        bool
	}{
		{"Radio Paradise Main Mix (EU) 320k AAC", "AAC", "US", paradise, 320, 319146, false},
		{"Radio Paradise Rock Mix 320k AAC", "AAC", "US", rock, 320, 15441, false},
		{"Radio Paradise Mellow Mix 320k AAC", "AAC", "US", mellow, 320, 7974, false},
		{"Radio Paradise Main Mix 128 AAC", "AAC", "US", paradise, 128, 6626, false},
		{"Ellinikos 93.2", "MP3", "GR", greek, 128, 6203, false},
		{
			"BBC Radio 6 Music", "UNKNOWN", "GB",
			"alternative,blues,dance,eclectic,electronic,experimental,funk,grime,hip hop,house", 0, 3361, true,
		},
		{"Radio Paradise Rock Mix FLAC", "OGG", "US", rock, 1441, 2920, false},
		{"SomaFM Sonic Universe (128k MP3)", "MP3", "US", "avant-garde,eclectic,jazz", 128, 2537, false},
		{"Radio Paradise Mellow Mix FLAC", "OGG", "US", mellow, 1441, 2376, false},
		{"Radio Paradise Main Mix (EU) 64k AAC", "AAC", "US", paradise, 64, 1868, false},
		{"NTS Radio 1", "MP3", "GB", nts, 256, 1850, false},
		{"Radio Paradise Main Mix FLAC", "OGG", "US", paradise, 1441, 1737, false},
		{"Radio Paradise World/Etc Mix 320k AAC", "AAC", "US", world, 320, 1511, false},
		{"Radio Paradise Main Mix (EU) FLAC+meta", "OGG", "US", paradise, 1442, 1361, false},
		{"NTS Radio 2", "MP3", "GB", nts, 256, 1359, false},
		{"Talk Radio Europe", "MP3", "ES", "eclectic,news,sport,talk", 128, 1293, false},
		{"FIP (no pub)", "UNKNOWN", "FR", "eclectic,m3u8,public radio,radio france", 0, 1228, true},
		{"Le Bon Mix HiFi Flac 1411 Kbps", "OGG", "FR", "eclectic,electro,jazz,pop,rock,world", 0, 1168, false},
		{"Radio Paradise Mellow Mix 64k AAC", "AAC", "US", mellow, 64, 1063, false},
		{"Radio Paradise World/Etc Mix FLAC", "OGG", "US", world, 1441, 999, false},
		{"Mousikos 98.6", "AAC+", "GR", greek, 160, 933, false},
		{"Radio Paradise Rock Mix FLAC+meta", "OGG", "US", rock, 1442, 906, false},
	}

	found := make([]browser.Station, 0, browseBoardTotal)
	for i, row := range rows {
		found = append(found, browser.Station{
			UUID: fmt.Sprintf("00000000-0000-4000-8000-%012d", i), Name: row.name,
			URL: "https://radio.example/" + strings.ReplaceAll(row.name, " ", "-"), Codec: row.codec,
			CountryCode: row.country, Tags: strings.Split(row.tags, ","), Bitrate: row.kbps, Votes: row.votes,
			HLS: row.hls, LastCheckOK: true,
		})
	}

	for i := len(found); i < browseBoardTotal; i++ {
		found = append(found, browser.Station{
			UUID: fmt.Sprintf("00000000-0000-4000-8000-%012d", i), Name: fmt.Sprintf("Eclectic %d", i),
			URL: fmt.Sprintf("https://radio.example/eclectic-%d", i), Codec: "MP3", CountryCode: "US",
			Tags: []string{"eclectic"}, Bitrate: 128, Votes: browseBoardTotal - i, LastCheckOK: true,
		})
	}

	return found
}

// importBoardPlaylist returns the stations of the playlist the Import board reads, in its order.
//
// Returns:
//   - []stations.Entry: the stations.
func importBoardPlaylist() []stations.Entry {
	return []stations.Entry{
		{Name: "SomaFM · Secret Agent", URL: "https://ice1.somafm.com/secretagent-128-mp3"},
		{Name: "SomaFM · Lush", URL: "https://ice1.somafm.com/lush-128-mp3"},
		{Name: "Radio Paradise · Mellow Mix", URL: "https://stream.radioparadise.com/mellow-128"},
		{Name: "NTS Radio 2", URL: "https://stream-relay-geo.ntslive.net/stream2"},
		{Name: "SomaFM · Groove Salad", URL: "https://ice1.somafm.com/groovesalad-128-mp3"},
		{Name: "KEXP 90.3", URL: "https://kexp.streamguys1.com/kexp160.aac"},
	}
}
