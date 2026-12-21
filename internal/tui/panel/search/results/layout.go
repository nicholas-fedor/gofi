// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package results

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/search"
)

// resultKind is a kind of match.
type resultKind int

// lineKind is what one line of the search results shows.
type lineKind int

// shares holds how many rows of each kind of match one group shows, indexed by resultKind - 1.
type shares [resultKinds]int

// resultLine is one line of the search results.
type resultLine struct {
	// group is the index of the line's group.
	group int
	// index is the match's place among its group's matches of its kind, for a match's line.
	index int
	// what is what the line shows.
	what lineKind
	// kind is the kind of match, for a kind's label and a match's line.
	kind resultKind
}

// Kinds of match, in the order the results show them.
const (
	// kindArtist matches an album artist.
	kindArtist resultKind = iota + 1
	// kindAlbum matches an album title.
	kindAlbum
	// kindTrack is a track, which a YouTube group calls a video.
	kindTrack
	// kindPlaylist is a playlist, which a source with playlists, such as YouTube, finds.
	kindPlaylist
	// resultKinds is how many kinds of match there are.
	resultKinds = int(kindPlaylist)
)

// Kinds of line.
const (
	// lineHeader is a group's header: the source's name, its count, and its status.
	lineHeader lineKind = iota + 1
	// lineLabel names the kind of the matches below it, such as ARTISTS.
	lineLabel
	// lineItem is one match, which the cursor can select.
	lineItem
	// lineBlank is an empty line between groups or between kinds.
	lineBlank
)

// Rows per kind, from the design boards.
const (
	// allArtists is the most artists a group shows when every source is searched.
	allArtists = 3
	// allAlbums is the most albums a group shows when every source is searched.
	allAlbums = 5
	// allTracks is the most tracks a group shows when every source is searched.
	allTracks = 10
	// allPlaylists is the most playlists a group shows when every source is searched.
	allPlaylists = 5
	// kindGap is the blank line between kinds when the results have room for it.
	kindGap = 1
	// labelCost is the label that comes with the first row of a kind.
	labelCost = 1
)

// lines lays out the results for a panel rows lines tall.
//
// When every source is searched, each group shows up to 3 artists, 5 albums, 10 tracks, and 5
// playlists, with a blank line between kinds. When that does not fit, the blank lines go first.
// Then the rows are shared out among the kinds one at a time, which leaves every kind some rows and
// every group its header.
//
// When one source is searched, it shows up to 50 of each kind.
//
// Parameters:
//   - rows: how many lines fit inside the panel, or 0 or less for no limit.
//
// Returns:
//   - []resultLine: the lines.
func (l *List) lines(rows int) []resultLine {
	if l.scope != "" {
		limit := search.Limit(l.scope)
		one := shares{limit, limit, limit, limit}

		return layoutLines(l.groups, wanted(l.groups, one), kindGap)
	}

	want := wanted(l.groups, shares{allArtists, allAlbums, allTracks, allPlaylists})

	spaced := layoutLines(l.groups, want, kindGap)
	if rows <= 0 || len(spaced) <= rows {
		return spaced
	}

	tight := layoutLines(l.groups, want, 0)
	if len(tight) <= rows {
		return tight
	}

	fitted := layoutLines(l.groups, shareOut(want, rows-fixedLines(want)), 0)

	return fitted[:min(len(fitted), rows)]
}

// fixedLines returns how many lines the groups take besides their rows: the headers and the
// blank lines between groups.
//
// Parameters:
//   - want: how many rows of each kind each group would show.
//
// Returns:
//   - int: the number of lines.
func fixedLines(want []shares) int {
	fixed := len(want)

	for i := 1; i < len(want); i++ {
		if sum(want[i-1]) > 0 || sum(want[i]) > 0 {
			fixed++
		}
	}

	return fixed
}

// kindCount returns how many matches of kind results hold.
//
// Parameters:
//   - results: the matches.
//   - kind: the kind of match.
//
// Returns:
//   - int: the number of matches.
func kindCount(results *catalog.Results, kind resultKind) int {
	switch kind {
	case kindArtist:
		return len(results.Artists)
	case kindAlbum:
		return len(results.Albums)
	case kindTrack:
		return len(results.Tracks)
	case kindPlaylist:
		return len(results.Playlists)
	default:
		return 0
	}
}

// kindLabel returns the label of a kind of match in a group: VIDEOS for the tracks of a source
// whose kind plays videos, such as YouTube, and the kind's own label otherwise.
//
// Parameters:
//   - group: the group the matches belong to.
//   - kind: the kind of match.
//   - kinds: declares which kinds of source play videos, or nil.
//
// Returns:
//   - string: the label.
func kindLabel(group *Group, kind resultKind, kinds accounts.Declarer) string {
	if kind == kindTrack && accounts.DeclarationOf(group.Source.Key, kinds).PlaysVideos {
		return "VIDEOS"
	}

	return labelText(kind)
}

// labelText returns the label of a kind of match, such as ARTISTS.
//
// Parameters:
//   - kind: the kind of match.
//
// Returns:
//   - string: the label.
func labelText(kind resultKind) string {
	switch kind {
	case kindArtist:
		return "ARTISTS"
	case kindAlbum:
		return "ALBUMS"
	case kindTrack:
		return "TRACKS"
	case kindPlaylist:
		return "PLAYLISTS"
	default:
		return ""
	}
}

// layoutLines lays out the groups with counts[i] rows of each kind for group i.
//
// Parameters:
//   - groups: the groups.
//   - counts: how many rows of each kind each group shows.
//   - gap: how many blank lines go between the kinds of one group.
//
// Returns:
//   - []resultLine: the lines.
func layoutLines(groups []Group, counts []shares, gap int) []resultLine {
	var lines []resultLine

	for i := range groups {
		if i > 0 && (sum(counts[i-1]) > 0 || sum(counts[i]) > 0) {
			lines = append(lines, resultLine{group: i, index: 0, what: lineBlank, kind: 0})
		}

		lines = append(lines, resultLine{group: i, index: 0, what: lineHeader, kind: 0})

		for kind := kindArtist; kind <= kindPlaylist; kind++ {
			rows := counts[i][kind-1]
			if rows == 0 {
				continue
			}

			if kind != firstKind(counts[i]) {
				lines = appendBlanks(lines, i, gap)
			}

			lines = append(lines, resultLine{group: i, index: 0, what: lineLabel, kind: kind})

			for index := range rows {
				lines = append(lines, resultLine{group: i, index: index, what: lineItem, kind: kind})
			}
		}
	}

	return lines
}

// appendBlanks adds count blank lines of a group to lines.
//
// Parameters:
//   - lines: the lines so far.
//   - group: the index of the group.
//   - count: how many blank lines to add.
//
// Returns:
//   - []resultLine: the lines with the blanks added.
func appendBlanks(lines []resultLine, group, count int) []resultLine {
	for range count {
		lines = append(lines, resultLine{group: group, index: 0, what: lineBlank, kind: 0})
	}

	return lines
}

// firstKind returns the first kind a group shows rows of.
//
// Parameters:
//   - counts: how many rows of each kind the group shows.
//
// Returns:
//   - resultKind: the kind, or 0 when the group shows no rows.
func firstKind(counts shares) resultKind {
	for kind := kindArtist; kind <= kindPlaylist; kind++ {
		if counts[kind-1] > 0 {
			return kind
		}
	}

	return 0
}

// shareOut shares budget lines out among the kinds of every group, one row per kind at a time in
// display order, until each kind has the rows it wants or the budget runs out. A kind's first row
// costs one more line, for its label.
//
// Parameters:
//   - want: how many rows of each kind each group would show.
//   - budget: how many lines the rows and labels may take.
//
// Returns:
//   - []shares: how many rows of each kind each group shows.
func shareOut(want []shares, budget int) []shares {
	got := slices.Repeat([]shares{{}}, len(want))

	for budget > 0 {
		spent := budget

		for group := range want {
			budget = shareRound(&got[group], &want[group], budget)
		}

		if budget == spent {
			break
		}
	}

	return got
}

// shareRound gives each kind of one group that wants more rows one more row, while the budget
// lasts.
//
// Parameters:
//   - got: the group's rows so far, updated in place.
//   - want: how many rows of each kind the group would show.
//   - budget: the lines left.
//
// Returns:
//   - int: the lines left after this round.
func shareRound(got, want *shares, budget int) int {
	for kind := range want {
		if got[kind] >= want[kind] {
			continue
		}

		cost := 1
		if got[kind] == 0 {
			cost += labelCost
		}

		if cost <= budget {
			got[kind]++

			budget -= cost
		}
	}

	return budget
}

// sum adds up a group's rows.
//
// Parameters:
//   - counts: how many rows of each kind the group shows.
//
// Returns:
//   - int: the total.
func sum(counts shares) int {
	total := 0
	for _, count := range counts {
		total += count
	}

	return total
}

// wanted returns how many rows of each kind each group would show with no height limit.
//
// Parameters:
//   - groups: the groups.
//   - most: the most rows of each kind a group shows.
//
// Returns:
//   - []shares: the rows of each kind, per group.
func wanted(groups []Group, most shares) []shares {
	want := make([]shares, 0, len(groups))

	for i := range groups {
		var counts shares

		if groups[i].status == statusDone {
			for kind := kindArtist; kind <= kindPlaylist; kind++ {
				counts[kind-1] = min(kindCount(&groups[i].Results, kind), most[kind-1])
			}
		}

		want = append(want, counts)
	}

	return want
}
