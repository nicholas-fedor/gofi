// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package results

import (
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/search"
)

// Status is where one source's part of a search stands.
type Status int

// Group is one source's slot in the results of a search.
type Group struct {
	// Err is why the source gave no matches, for a source that timed out or failed.
	Err error
	// Source is the source the group shows.
	Source search.Participant
	// Results are the source's matches, once it answered.
	Results catalog.Results
	// Took is how long the source took to answer, once it answered.
	Took time.Duration
	// Status is where the source's part of the search stands.
	Status Status
}

// List is the results of one search: each source's group in scope, the cursor and how far the
// results scroll.
//
// It holds no lock, so only the update loop may use it.
type List struct {
	// avail returns how much of a track its source lets gofi play.
	avail func(track *catalog.Track) catalog.Availability
	// kinds declares which kinds of source play videos and which hold tracks their users post.
	// It is nil to declare none.
	kinds accounts.Declarer
	// scope is the Key of the one source searched, or "" for every source in search. A scope
	// that matches no source is kept as given.
	scope string
	// groups are the slots of the search, in the order of the members.
	groups []Group
	// cursor is the result under the cursor.
	cursor RowKey
	// offset is the first line shown when the results scroll.
	offset int
	// rows is how many lines fit inside the panel, or 0 when not known yet.
	rows int
}

// Group statuses.
const (
	// Searching waits for the source's answer.
	Searching Status = iota + 1
	// Done holds the source's matches.
	Done
	// TimedOut marks a source that did not answer within its timeout.
	TimedOut
	// Failed marks a source whose search failed.
	Failed
	// Out marks a source that is not in search, which a search of every source skips.
	Out
)

// New returns an empty list of every source in scope, with no height known yet.
//
// Parameters:
//   - avail: how much of a track its source lets gofi play, which dims a track that does not
//     play in full and keeps the cursor off it.
//   - kinds: declares which kinds of source play videos and which hold tracks their users post.
//     Nil declares none.
//
// Returns:
//   - *List: the list.
func New(avail func(track *catalog.Track) catalog.Availability, kinds accounts.Declarer) *List {
	return &List{
		avail:  avail,
		kinds:  kinds,
		scope:  "",
		groups: nil,
		cursor: RowKey{Key: "", Kind: 0, Index: 0},
		offset: 0,
		rows:   0,
	}
}

// Answer stores one source's answer and keeps the cursor's line in view.
//
// A source the list does not wait for, such as one that answered already, is left as it is.
//
// Parameters:
//   - key: the Key of the source that answered.
//   - answer: its answer.
//
// Returns:
//   - bool: whether the list was waiting for the source's answer.
func (l *List) Answer(key string, answer *search.Answer) bool {
	at := slices.IndexFunc(l.groups, func(group Group) bool { return group.Source.Key == key })
	if at < 0 || l.groups[at].Status != Searching {
		return false
	}

	l.groups[at] = answered(l.groups[at].Source, answer)
	l.Follow()

	return true
}

// Fit fits the list to a panel rows lines tall inside its border, which decides how the
// results are cut and scrolled.
//
// Parameters:
//   - rows: how many lines fit inside the panel.
func (l *List) Fit(rows int) {
	l.rows = rows
	l.Follow()
}

// Groups returns each source's group, in the order of the members.
//
// Returns:
//   - []Group: the groups, in a new slice, or nil with no query.
func (l *List) Groups() []Group {
	return slices.Clone(l.groups)
}

// Restart empties the list for a new search in scope and gives each member its slot.
//
// A member asked waits for its answer, and the rest are out of search. It puts the cursor on the
// first result.
//
// Parameters:
//   - scope: the Key of the one source searched, or "" for every source in search.
//   - members: the sources the list shows, in display order, or none with no query.
//   - asked: the members the search asks.
func (l *List) Restart(scope string, members, asked []search.Participant) {
	l.scope = scope
	l.cursor = RowKey{Key: "", Kind: 0, Index: 0}
	l.offset = 0
	l.groups = nil

	if members == nil {
		return
	}

	l.groups = make([]Group, 0, len(members))
	for _, member := range members {
		status := Out
		if slices.ContainsFunc(asked, func(target search.Participant) bool { return target.Key == member.Key }) {
			status = Searching
		}

		l.groups = append(l.groups, Group{
			Err: nil, Source: member, Results: catalog.Results{}, Took: 0, Status: status,
		})
	}
}

// Scope returns the source the list shows the matches of.
//
// Returns:
//   - string: the Key of the one source searched, or "" for every source in search.
func (l *List) Scope() string {
	return l.scope
}

// answered returns the group that shows a source's answer.
//
// Parameters:
//   - source: the source that answered.
//   - answer: its answer.
//
// Returns:
//   - Group: the group, holding a copy of the matches.
func answered(source search.Participant, answer *search.Answer) Group {
	group := Group{Err: answer.Err, Source: source, Results: catalog.Results{}, Took: answer.Took, Status: 0}

	switch answer.Status() {
	case search.StatusFound:
		group.Status = Done
		group.Results = catalog.Results{
			Artists:   slices.Clone(answer.Results.Artists),
			Albums:    slices.Clone(answer.Results.Albums),
			Tracks:    slices.Clone(answer.Results.Tracks),
			Playlists: slices.Clone(answer.Results.Playlists),
		}
	case search.StatusTimedOut:
		group.Status = TimedOut
	default:
		group.Status = Failed
	}

	return group
}
