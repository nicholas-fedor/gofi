// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/listing"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
	"github.com/nicholas-fedor/gofi/internal/sources/search/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	tuimocks "github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
)

// fakeSearcher is a scripted source that records the searches it is asked.
type fakeSearcher struct {
	// reply answers a search.
	reply func(ctx context.Context) (sources.Results, error)
	// queries are the queries of the searches so far.
	queries []string
	// limits are the limits of the searches so far.
	limits []int
	// mu guards queries and limits.
	mu sync.Mutex
}

// searchFakes holds the browser and the searcher of each source a search model lists, by key.
type searchFakes struct {
	// browsers are the sources' browsers.
	browsers map[string]*fakeBrowser
	// searchers are the sources' searchers.
	searchers map[string]*fakeSearcher
}

// Keys of the servers the search model lists, as the search boards name them.
const (
	// jellyfinKey is the key of the Jellyfin server.
	jellyfinKey = "jellyfin:2"
	// navidromeKey is the key of the Navidrome server.
	navidromeKey = "navidrome:1"
	// plexKey is the key of the Plex server, which is out of search.
	plexKey = "plex:3"
)

// Errors the scripted sources fail with.
var (
	// errHTTP500 stands in for a server that fails the search.
	errHTTP500 = errors.New("HTTP 500")
)

var _ search.Searcher = (*fakeSearcher)(nil)

// Search records the search and answers it with the scripted reply.
func (f *fakeSearcher) Search(ctx context.Context, query string, limit int) (sources.Results, error) {
	f.mu.Lock()
	f.queries = append(f.queries, query)
	f.limits = append(f.limits, limit)
	f.mu.Unlock()

	return f.reply(ctx)
}

// asked returns the queries and the limits of the searches so far.
func (f *fakeSearcher) asked() ([]string, []int) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.queries), slices.Clone(f.limits)
}

// answerWith returns a reply that answers with found, or fails with err, after delay, or fails
// with the context's error when the context ends first.
func answerWith(delay time.Duration, found sources.Results, err error) func(context.Context) (sources.Results, error) {
	return func(ctx context.Context) (sources.Results, error) {
		select {
		case <-time.After(delay):
			return found, err
		case <-ctx.Done():
			return sources.Results{}, fmt.Errorf("fake: %w", ctx.Err())
		}
	}
}

// hangs is a reply that waits for its context to end, as a server that never answers does.
func hangs(ctx context.Context) (sources.Results, error) {
	<-ctx.Done()

	return sources.Results{}, fmt.Errorf("fake: %w", ctx.Err())
}

// boardMembers returns the sources the search boards show, out of order: Local, Jellyfin and
// Navidrome in search, and Plex out of it.
func boardMembers(localSrc, jellyfin, navidrome, plex search.Searcher) []search.Participant {
	return []search.Participant{
		{Searcher: plex, Key: "plex:3", Name: "Plex", InSearch: false},
		{Searcher: navidrome, Key: "navidrome:1", Name: "Navidrome", InSearch: true},
		{Searcher: localSrc, Key: "local", Name: "Local", InSearch: true},
		{Searcher: jellyfin, Key: "jellyfin:2", Name: "Jellyfin", InSearch: true},
	}
}

// idleMembers returns the board's sources with fakes that find nothing, and Plex as a mock that
// fails the test if it is asked.
func idleMembers(t *testing.T) []search.Participant {
	t.Helper()

	nothing := func() *fakeSearcher {
		return &fakeSearcher{reply: answerWith(0, sources.Results{}, nil)}
	}

	return boardMembers(nothing(), nothing(), nothing(), mocks.NewMockSearcher(t))
}

// boardResults returns the matches the Local group of the search boards shows for "boards".
func boardResults() sources.Results {
	albums := []struct {
		title string
		year  int
	}{
		{"Music Has the Right to Children", 1998},
		{"Geogaddi", 2002},
		{"Tomorrow’s Harvest", 2013},
		{"The Campfire Headphase", 2005},
		{"Trans Canada Highway", 2006},
		{"In a Beautiful Place Out in the Country", 2000},
	}

	tracks := []struct {
		title, album string
		length       time.Duration
	}{
		{"Roygbiv", albums[0].title, designtest.MinSec(2, 31)},
		{"Dayvan Cowboy", albums[4].title, designtest.MinSec(5, 0)},
		{"Olson", albums[0].title, designtest.MinSec(1, 31)},
		{"Reach for the Dead", albums[2].title, designtest.MinSec(4, 48)},
		{"Kid for Today", albums[5].title, designtest.MinSec(6, 44)},
		{"Telephasic Workshop", albums[0].title, designtest.MinSec(6, 35)},
		{"Music Is Math", albums[1].title, designtest.MinSec(5, 21)},
		{"Dawn Chorus", albums[1].title, designtest.MinSec(3, 55)},
		{"Chromakey Dreamcoat", albums[3].title, designtest.MinSec(5, 57)},
		{"Aquarius", albums[0].title, designtest.MinSec(5, 58)},
	}

	found := sources.Results{
		Artists: []sources.Artist{{Source: "local", Ref: "Boards of Canada", Name: "Boards of Canada", Albums: 6}},
	}

	for _, album := range albums {
		found.Albums = append(found.Albums, sources.Album{
			Source: "local", Ref: "Boards of Canada\x1f" + album.title, Title: album.title,
			Artist: "Boards of Canada", Year: album.year,
		})
	}

	for i := range 36 {
		track := sources.Track{
			Source: "local", Ref: fmt.Sprintf("/music/boc/%02d.flac", i+1), Title: fmt.Sprintf("Track %d", i+1),
			Artist: "Boards of Canada", Album: albums[0].title, Duration: designtest.MinSec(4, 0),
		}

		if i < len(tracks) {
			track.Title, track.Album, track.Duration = tracks[i].title, tracks[i].album, tracks[i].length
		}

		found.Tracks = append(found.Tracks, track)
	}

	return found
}

// boardState returns the search the 80x24 board shows for "boards": Local answered in 18 ms,
// Jellyfin failed with HTTP 500, Navidrome is still searching and Plex is out of search. The
// panel is rows lines tall inside, or has no limit for 0.
func boardState(t *testing.T, rows int) *searchState {
	t.Helper()

	s := newSearchState(t.Context(), idleMembers(t))
	s.resize(rows)
	require.NotNil(t, s.setQuery("boards"))
	require.Len(t, s.tick(searchTickMsg{gen: s.gen}), 3)

	for _, msg := range []searchAnswerMsg{
		{key: "local", answer: search.Answer{Results: boardResults(), Took: 18 * time.Millisecond}, gen: s.gen},
		{key: "jellyfin:2", answer: search.Answer{Err: errHTTP500, Took: 30 * time.Millisecond}, gen: s.gen},
	} {
		s.answer(&msg)
	}

	return s
}

// singleState returns a search scoped to Navidrome, which answered in 41 ms with one artist,
// three albums and twelve tracks. The panel is rows lines tall inside.
func singleState(t *testing.T, rows int) *searchState {
	t.Helper()

	board := boardResults()
	found := sources.Results{
		Artists: []sources.Artist{{Source: "navidrome:1", Ref: "ar-1", Name: "Boards of Canada", Albums: 9}},
		Albums:  slices.Clone(board.Albums[:3]),
		Tracks:  slices.Clone(board.Tracks[:12]),
	}

	s := newSearchState(t.Context(), idleMembers(t))
	s.resize(rows)
	require.NotNil(t, s.setQuery("boards"))

	answers := answersOf(t, s.tick(tickOf(t, s.setScope("navidrome:1"))))
	require.Len(t, answers, 1)

	answers[0].answer = search.Answer{Results: found, Took: 41 * time.Millisecond}
	s.answer(&answers[0])

	return s
}

// tickOf runs a command that delivers a searchTickMsg and returns the tick.
func tickOf(t *testing.T, cmd tea.Cmd) searchTickMsg {
	t.Helper()
	require.NotNil(t, cmd)

	msg, ok := cmd().(searchTickMsg)
	require.True(t, ok, "the command delivers a tick")

	return msg
}

// answersOf runs commands that each deliver a searchAnswerMsg and returns the answers.
func answersOf(t *testing.T, cmds []tea.Cmd) []searchAnswerMsg {
	t.Helper()

	msgs := make([]searchAnswerMsg, 0, len(cmds))

	for _, cmd := range cmds {
		msg, ok := cmd().(searchAnswerMsg)
		require.True(t, ok, "the command delivers an answer")

		msgs = append(msgs, msg)
	}

	return msgs
}

// statuses returns the name and status of each group.
func statuses(s *searchState) map[string]searchStatus {
	out := make(map[string]searchStatus, len(s.groups))
	for _, group := range s.groups {
		out[group.source.Name] = group.status
	}

	return out
}

// searchModel builds an 80x24 model over the sources of the search boards, in display order:
// Local, Jellyfin and Navidrome in search, and Plex out of it. Each source lists 30 albums, in
// every order a server offers, and finds nothing until a test sets its searcher's reply. The
// controller mock has no expectations.
func searchModel(t *testing.T) (*Model, *tuimocks.MockControls, searchFakes) {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	// entries lists each source with its name and whether it is in search.
	entries := []struct {
		// key is the source's key.
		key string
		// name is the source's display name.
		name string
		// inSearch is whether a search of every source asks it.
		inSearch bool
	}{
		{sources.LocalKey, localName, true},
		{jellyfinKey, "Jellyfin", true},
		{navidromeKey, "Navidrome", true},
		{plexKey, "Plex", false},
	}

	fakes := searchFakes{browsers: map[string]*fakeBrowser{}, searchers: map[string]*fakeSearcher{}}
	lineup := make([]Source, 0, len(entries))

	for _, entry := range entries {
		browser := listingBrowser(entry.key, 30, 30)
		searcher := &fakeSearcher{reply: answerWith(0, sources.Results{}, nil)}

		fakes.browsers[entry.key], fakes.searchers[entry.key] = browser, searcher
		lineup = append(lineup, Source{
			Browser: browser, Searcher: searcher, Err: nil, Sorts: listing.AlbumSorts(), Key: entry.key,
			Name: entry.name, Kind: "subsonic", Status: StatusUnchecked, InSearch: entry.inSearch,
		})
	}

	ctrl := tuimocks.NewMockControls(t)
	m := NewModel(t.Context(), ctrl, &Options{
		Sources: lineup, Log: zerolog.Nop(), Theme: "gofi", Appearance: "dark", Themes: themes,
	})

	drain(t, m, send(m, tea.WindowSizeMsg{Width: 80, Height: 24}))

	return m, ctrl, fakes
}

// navidromeResults returns what the Navidrome server finds for "boards": the artist, one album
// and two tracks.
func navidromeResults() sources.Results {
	return sources.Results{
		Artists: []sources.Artist{{Source: navidromeKey, Ref: "ar-1", Name: boardArtist, Albums: 9}},
		Albums: []sources.Album{{
			Source: navidromeKey, Ref: "al-1", Title: "Geogaddi", Artist: boardArtist, Year: 2002, Tracks: 2,
			Duration: designtest.MinSec(9, 16),
		}},
		Tracks: []sources.Track{
			{Source: navidromeKey, Ref: "tr-1", Title: "Music Is Math", Artist: boardArtist, Album: "Geogaddi"},
			{Source: navidromeKey, Ref: "tr-2", Title: "Dawn Chorus", Artist: boardArtist, Album: "Geogaddi"},
		},
	}
}

// send hands m one message and returns the command it starts, without running it.
func send(m *Model, msg tea.Msg) tea.Cmd {
	_, cmd := m.Update(msg)

	return cmd
}

// typed presses the keys that type text, one rune at a time, and returns the command of the
// last key, which is the debounce of the full text.
func typed(m *Model, text string) tea.Cmd {
	var cmd tea.Cmd

	for _, r := range text {
		cmd = send(m, keyRune(r))
	}

	return cmd
}

// keyCode builds the key press of a key with no text, such as enter or the arrows.
func keyCode(code rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code}
}

// searched opens the Search view, types query and lands every source's answer. A tick of the
// current generation stands in for the debounce, so the test does not wait for it.
func searched(t *testing.T, m *Model, query string) {
	t.Helper()

	send(m, keyRune('/'))
	typed(m, query)
	drain(t, m, send(m, searchTickMsg{gen: m.view.search.gen}))
}

// statusOfSource returns the status of the source with key.
func statusOfSource(t *testing.T, m *Model, key string) Status {
	t.Helper()

	src, ok := m.lineup.byKey(key)
	require.True(t, ok)

	return src.Status
}

// headerRow returns the top row of the model's frame as plain text.
func headerRow(m *Model) string {
	return strings.Split(plainFrame(m), "\n")[0]
}
