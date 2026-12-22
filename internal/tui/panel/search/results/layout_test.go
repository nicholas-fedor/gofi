// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package results

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
)

// describe writes lines compactly. A header is H and the group, a label is L and the kind's letter,
// a row is the kind's letter and the index, and a blank line is -.
//
// The letters are a for artists, b for albums, t for tracks, and p for playlists.
//
// Parameters:
//   - lines: the lines.
//
// Returns:
//   - string: the text.
func describe(lines []resultLine) string {
	letters := map[resultKind]string{kindArtist: "a", kindAlbum: "b", kindTrack: "t", kindPlaylist: "p"}
	parts := make([]string, 0, len(lines))

	for _, line := range lines {
		switch line.what {
		case lineHeader:
			parts = append(parts, fmt.Sprintf("H%d", line.group))
		case lineLabel:
			parts = append(parts, "L"+letters[line.kind])
		case lineItem:
			parts = append(parts, fmt.Sprintf("%s%d", letters[line.kind], line.index))
		default:
			parts = append(parts, "-")
		}
	}

	return strings.Join(parts, " ")
}

// rowsOf writes count rows of one kind.
//
// Parameters:
//   - letter: the kind's letter.
//   - count: how many rows to write.
//
// Returns:
//   - string: the text.
func rowsOf(letter string, count int) string {
	parts := make([]string, 0, count)
	for i := range count {
		parts = append(parts, fmt.Sprintf("%s%d", letter, i))
	}

	return strings.Join(parts, " ")
}

// youtubeState returns the results the YouTube search board shows for "teardrop".
//
// Local answered in 18 ms with Mezzanine's Teardrop, Jellyfin is still searching, Navidrome timed
// out, and Plex is out of search. YouTube answered in 2.8 s with ten videos and ten playlists. The
// panel is rows lines tall inside.
//
// Parameters:
//   - t: the test.
//   - rows: how many lines fit inside the border.
//
// Returns:
//   - *List: the list.
func youtubeState(t *testing.T, rows int) *List {
	t.Helper()

	members := append(library.IdleSearchMembers(t), search.Participant{
		Searcher: &library.Searcher{Reply: library.AnswerWith(0, catalog.Results{}, nil)},
		Key:      accounts.YouTubeKey, Name: "YouTube", InSearch: true,
	})

	l := restarted(t, rows, "", members)

	teardrop := catalog.Results{Tracks: []catalog.Track{{
		Source: source.LocalKey, Ref: "/music/teardrop.flac", Title: "Teardrop", Artist: "Massive Attack",
		Album: "Mezzanine", Duration: designtest.MinSec(5, 29),
	}}}

	require.True(t, l.Answer(source.LocalKey, &search.Answer{Results: teardrop, Took: 18 * time.Millisecond}))
	require.True(t, l.Answer(library.SearchNavidromeKey, &search.Answer{Err: library.TimedOut(t.Context()).Err, Took: 5 * time.Second}))
	require.True(t, l.Answer(accounts.YouTubeKey, &search.Answer{
		Results: library.YouTubeSearchResults(), Took: 2800 * time.Millisecond,
	}))

	return l
}

// TestSearchLines covers the layout of the results.
//
// Every source searched shows up to 3 artists, 5 albums, 10 tracks, and 5 playlists with blank
// lines between kinds while they fit, and drops those blank lines first. Then it shares the rows
// out among the kinds as the 80x24 board does, and keeps every header while it can.
//
// One source searched shows up to 50 of each kind and cuts none to fit, for the view to scroll.
func TestSearchLines(t *testing.T) {
	t.Parallel()

	spaced := "H0 La a0 - Lb " + rowsOf("b", 5) + " - Lt " + rowsOf("t", 10) + " - H1 H2 H3"

	// tests lists each panel height and the lines it gives.
	tests := []struct {
		// name names the case.
		name string
		// list builds the results.
		list func(t *testing.T, rows int) *List
		// want describes the lines.
		want string
		// rows is the inside height of the panel.
		rows int
	}{
		{name: "no limit", list: boardList, rows: 0, want: spaced},
		{name: "fits with blank lines", list: boardList, rows: 26, want: spaced},
		{
			name: "drops the blank lines between kinds", list: boardList, rows: 25,
			want: "H0 La a0 Lb " + rowsOf("b", 5) + " Lt " + rowsOf("t", 10) + " - H1 H2 H3",
		},
		{
			name: "80x24 board", list: boardList, rows: 15,
			want: "H0 La a0 Lb b0 b1 b2 Lt t0 t1 t2 - H1 H2 H3",
		},
		{name: "room for one kind", list: boardList, rows: 8, want: "H0 La a0 - H1 H2 H3"},
		{name: "headers only", list: boardList, rows: 5, want: "H0 H1 H2 H3"},
		{name: "not even every header", list: boardList, rows: 3, want: "H0 H1 H2"},
		{
			name: "one source scrolls", list: singleList, rows: 15,
			want: "H0 La a0 - Lb b0 b1 b2 - Lt " + rowsOf("t", 12),
		},
		{
			name: "YouTube board", list: youtubeState, rows: 27,
			want: "H0 Lt t0 - H1 H2 H3 - H4 Lt " + rowsOf("t", 10) + " - Lp " + rowsOf("p", 5),
		},
		{
			name: "YouTube alone", rows: 27, want: "H0 Lt " + rowsOf("t", 10) + " - Lp " + rowsOf("p", 10),
			list: func(t *testing.T, rows int) *List {
				t.Helper()

				l := youtubeState(t, rows)
				l.scope = accounts.YouTubeKey
				l.groups = l.groups[len(l.groups)-1:]

				return l
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			l := tt.list(t, tt.rows)

			assert.Equal(t, tt.want, describe(l.lines(tt.rows)))
		})
	}
}

// TestShareOut covers sharing rows out one kind at a time in display order. A kind's first row
// pays for its label. Kinds that want nothing more step aside for the rest.
func TestShareOut(t *testing.T) {
	t.Parallel()

	// tests lists each budget and the rows it gives.
	tests := []struct {
		// name names the case.
		name string
		// want is what each group would show.
		want []shares
		// got is what each group should show.
		got []shares
		// budget is the lines to share.
		budget int
	}{
		{name: "nothing to share", want: []shares{{3, 5, 10}}, got: []shares{{}}, budget: 0},
		{name: "board", want: []shares{{1, 5, 10}, {}, {}, {}}, got: []shares{{1, 3, 3}, {}, {}, {}}, budget: 10},
		{name: "everything fits", want: []shares{{1, 2, 0}}, got: []shares{{1, 2, 0}}, budget: 20},
		{name: "no label without its row", want: []shares{{1, 5, 10}}, got: []shares{{1, 2, 0}}, budget: 5},
		{
			name: "groups in display order", want: []shares{{0, 0, 10}, {0, 0, 10}},
			got: []shares{{0, 0, 4}, {0, 0, 4}}, budget: 10,
		},
		{name: "videos and playlists", want: []shares{{0, 0, 10, 5}}, got: []shares{{0, 0, 4, 4}}, budget: 10},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.got, shareOut(tt.want, tt.budget))
		})
	}
}

// TestKindLabel covers the labels of the kinds of match. The group of a kind that declares videos,
// such as YouTube, calls its tracks "VIDEOS", and any other "TRACKS", while every group calls its
// playlists "PLAYLISTS".
func TestKindLabel(t *testing.T) {
	t.Parallel()

	youtube := Group{Source: search.Participant{Key: accounts.YouTubeKey, Name: "YouTube"}}
	local := Group{Source: search.Participant{Key: "local", Name: "Local"}}

	clips := Group{Source: search.Participant{Key: "clips:2", Name: "Clips"}}

	assert.Equal(t, "VIDEOS", kindLabel(&youtube, kindTrack, drivers))
	assert.Equal(t, "PLAYLISTS", kindLabel(&youtube, kindPlaylist, drivers))
	assert.Equal(t, "TRACKS", kindLabel(&local, kindTrack, drivers))
	assert.Equal(t, "ALBUMS", kindLabel(&youtube, kindAlbum, drivers))
	assert.Equal(t, "VIDEOS", kindLabel(&clips, kindTrack, clipKinds), "a kind that declares videos")
	assert.Equal(t, "TRACKS", kindLabel(&youtube, kindTrack, clipKinds), "a youtube kind that declares none")
	assert.Empty(t, labelText(resultKind(0)))
}
