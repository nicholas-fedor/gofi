// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"bytes"
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/sources/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// fakeTracks is a source's browser that lists tracks from memory and records the pages it is
// asked for. Its calls fail with the context's error once the context ends, as a server's
// would. Its album calls go to a mock with no expectations, so a test of the Tracks view that
// browses albums fails.
type fakeTracks struct {
	sources.Browser

	// err fails every Tracks call when set.
	err error
	// listing holds the tracks, in listing order.
	listing []sources.Track
	// queries records the track queries, in order.
	queries []sources.ListQuery
	// total is the total Tracks reports, or [sources.TotalUnknown].
	total int
}

// boardTrack is a track as the Tracks board lists it.
type boardTrack struct {
	// title is the track name.
	title string
	// artist is the track artist.
	artist string
	// album is the album name.
	album string
	// length is the track length.
	length time.Duration
}

// The Tracks board's listing.
const (
	// boardTrackTotal is how many tracks the Tracks board says the local files hold.
	boardTrackTotal = 8412
	// boardTrackCursor is the row the Tracks board highlights, Reckoner.
	boardTrackCursor = 4
)

// fakeTracks serves the Tracks view tests as a source that lists its tracks.
var _ sources.TrackBrowser = (*fakeTracks)(nil)

// errTrackLoad is the failure of a page of tracks in the tests.
var errTrackLoad = errors.New("server unreachable")

// Tracks records the query and returns its page of the listing.
//
// Parameters:
//   - ctx: the context, whose error fails the call.
//   - q: the page, which is recorded.
//
// Returns:
//   - sources.Page[sources.Track]: the page, with total as its total.
//   - error: the context's error, or err.
func (f *fakeTracks) Tracks(ctx context.Context, q sources.ListQuery) (sources.Page[sources.Track], error) {
	f.queries = append(f.queries, q)

	if ctx.Err() != nil {
		return sources.Page[sources.Track]{Items: nil, Total: 0}, ctx.Err()
	}

	if f.err != nil {
		return sources.Page[sources.Track]{Items: nil, Total: 0}, f.err
	}

	first := min(q.Offset, len(f.listing))
	last := min(first+q.Limit, len(f.listing))

	return sources.Page[sources.Track]{Items: f.listing[first:last], Total: f.total}, nil
}

// offsets returns the offsets of the track queries, in order.
//
// Returns:
//   - []int: the offsets.
func (f *fakeTracks) offsets() []int {
	all := make([]int, 0, len(f.queries))
	for _, q := range f.queries {
		all = append(all, q.Offset)
	}

	return all
}

// boardTracks returns the tracks the Tracks board lists from the local files, padded with
// untitled tracks to a full first page, so the window keeps the total the source reports. Each
// track's ref is its row.
func boardTracks() []sources.Track {
	named := []boardTrack{
		{"Dissolved Girl", "Massive Attack", "Mezzanine", mmss(6, 5)},
		{"Glory Box", "Portishead", "Dummy", mmss(5, 6)},
		{"La femme d’argent", "Air", "Moon Safari", mmss(7, 11)},
		{"Midnight in a Perfect World", "DJ Shadow", "Endtroducing.....", mmss(5, 2)},
		{"Reckoner", "Radiohead", "In Rainbows", mmss(4, 50)},
		{"Everything in Its Right Place", "Radiohead", "Kid A", mmss(4, 11)},
		{"Workinonit", "J Dilla", "Donuts", mmss(2, 57)},
		{"Since I Left You", "The Avalanches", "Since I Left You", mmss(4, 21)},
		{"Xtal", "Aphex Twin", "Selected Ambient Works 85–92", mmss(4, 54)},
		{"Roygbiv", "Boards of Canada", "Music Has the Right to Children", mmss(2, 31)},
		{"Unfinished Sympathy", "Massive Attack", "Blue Lines", mmss(5, 8)},
		{"Jóga", "Björk", "Homogenic", mmss(5, 5)},
		{"Svefn-g-englar", "Sigur Rós", "Ágætis byrjun", mmss(10, 4)},
		{"Rhymes Like Dimes", "MF DOOM", "Mm..Food", mmss(4, 19)},
		{"Hidden Place", "Björk", "Vespertine", mmss(5, 28)},
		{"Dawn Chorus", "Boards of Canada", "Geogaddi", mmss(3, 53)},
		{"Running Up That Hill", "Kate Bush", "Hounds of Love", mmss(5, 3)},
		{"Only Shallow", "My Bloody Valentine", "Loveless", mmss(4, 17)},
		{"1/1", "Brian Eno", "Ambient 1: Music for Airports", mmss(17, 21)},
		{"Check the Rhime", "A Tribe Called Quest", "The Low End Theory", mmss(3, 36)},
		{"Archangel", "Burial", "Untrue", mmss(3, 58)},
		{"Digital Love", "Daft Punk", "Discovery", mmss(4, 58)},
		{"Cherry-coloured Funk", "Cocteau Twins", "Heaven or Las Vegas", mmss(3, 12)}, //nolint:misspell // The song's title.
		{"Pink Moon", "Nick Drake", "Pink Moon", mmss(2, 4)},
		{"So What", "Miles Davis", "Kind of Blue", mmss(9, 22)},
	}

	tracks := trackListing(sources.LocalKey, paging.DefaultPageSize)
	for i, track := range named {
		tracks[i].Title, tracks[i].Artist, tracks[i].Album = track.title, track.artist, track.album
		tracks[i].Duration = track.length
	}

	return tracks
}

// tracksBoardPlayback returns the playback state of the Tracks board: the full layout boards'
// state, with the current entry, Dissolved Girl, being the first track of the board's listing.
func tracksBoardPlayback() playback.State {
	st := historyState()
	st.Queue[st.Index()].Item.Ref = boardTracks()[0].Ref

	return st
}

// trackListing returns n untitled tracks of the source with key, each with its row as its ref.
func trackListing(key string, n int) []sources.Track {
	tracks := make([]sources.Track, 0, n)
	for i := range n {
		tracks = append(tracks, sources.Track{
			Source: key, Ref: "track:" + strconv.Itoa(i), Title: "Track " + strconv.Itoa(i), Artist: "Artist",
			Album: "Album", Genre: "", Format: playback.Format{Codec: "", BitDepth: 0, SampleRate: 0}, Year: 0,
			Disc: 0, Number: 0, Duration: mmss(3, 0),
		})
	}

	return tracks
}

// trackSource returns a connected source with key and name that browses through browser.
func trackSource(key, name string, browser sources.Browser) Source {
	return Source{
		Browser: browser, Searcher: nil, Err: nil, Key: key, Name: name, Kind: key, Status: StatusConnected,
		InSearch: true,
	}
}

// listingTracks returns a browser that lists n tracks of the source with key and reports total.
func listingTracks(t *testing.T, key string, n, total int) *fakeTracks {
	t.Helper()

	return &fakeTracks{
		Browser: sourcemocks.NewMockBrowser(t), err: nil, listing: trackListing(key, n), queries: nil, total: total,
	}
}

// newTestTracks returns a Tracks view with rows visible rows over a source set of srcs, with
// the first active. It logs to logs and drives a controller mock with no expectations. The
// view has not been opened, so it lists nothing yet.
func newTestTracks(t *testing.T, rows int, logs *bytes.Buffer, srcs ...Source) (
	*trackState, *sourceSet, *mocks.MockControls,
) {
	t.Helper()

	log := zerolog.New(logs)
	lineup := newSourceSet(t.Context(), srcs)
	ctrl := mocks.NewMockControls(t)
	state := newTrackState(lineup, ctrl, testCall(t), nil, &log)

	require.Nil(t, state.resize(rows), "a view that is not open asks nothing")

	return state, lineup, ctrl
}

// shownTracks returns an open Tracks view with the rows of the 120x36 board that lists the
// local files from a browser of n tracks reporting total, with every page it asks for landed.
func shownTracks(t *testing.T, n, total int) (*trackState, *fakeTracks, *mocks.MockControls) {
	t.Helper()

	browser := listingTracks(t, sources.LocalKey, n, total)
	state, _, ctrl := newTestTracks(t, listRows(36), &bytes.Buffer{}, trackSource(sources.LocalKey, localName, browser))

	landTrackPages(t, state, state.open())

	return state, browser, ctrl
}

// landTrackPages runs cmd and every command the pages it delivers start, landing each page in
// state, until no command is left. It unpacks batches, as the program would.
func landTrackPages(t *testing.T, state *trackState, cmd tea.Cmd) {
	t.Helper()

	queue := []tea.Cmd{cmd}
	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]

		if next == nil {
			continue
		}

		switch msg := next().(type) {
		case tea.BatchMsg:
			queue = append(queue, msg...)
		case trackPageMsg:
			queue = append(queue, state.land(&msg))
		default:
			require.Failf(t, "unexpected message", "%T", msg)
		}
	}
}

// firstTrackRow returns the text of the first row the Tracks view shows at 120x36.
func firstTrackRow(t *testing.T, state *trackState) string {
	t.Helper()

	rows := trackRows(state, 0, listRows(36), &playback.Item{}, &favoriteMarks{}, gofiPalette(t))
	require.NotEmpty(t, rows)

	return rowText(&rows[0])
}
