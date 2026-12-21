// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package details

import (
	"context"
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// History counts the plays gofi heard of an item.
type History interface {
	// PlayCount returns how often gofi heard an item and when it last started, or the zero count.
	PlayCount(ctx context.Context, key history.Key) (catalog.PlayCount, error)
}

// Sources finds the connection of a source, whose server may count its tracks' plays.
type Sources interface {
	// ByKey returns the connection of the source with a key, and whether gofi lists it.
	ByKey(key string) (source.Connection, bool)
}

// Deps is what the dialog counts a track's plays with.
type Deps struct {
	// History counts the plays gofi heard, or is nil while gofi keeps none.
	History History
	// Sources finds the track's source, whose server counts the track's plays where it keeps
	// counts. It is nil without sources.
	Sources Sources
}

// countedMsg brings gofi's own play count of a track, and its server's where it keeps one.
type countedMsg struct {
	// ref is the counted track's Ref, by which a dialog for another track drops the counts.
	ref string
	// server is the server's count, valid while served.
	server catalog.PlayCount
	// gofi is the count of gofi's history.
	gofi catalog.PlayCount
	// served reports whether the track's server keeps counts and answered.
	served bool
}

// Play count copy, from the details board.
const (
	// playsLabel heads the row of a track's play counts.
	playsLabel = "Plays"
	// lastPlayed comes before when a track last played.
	lastPlayed = "last played "
	// onSource joins a server's count and its name, as in 48 on Navidrome.
	onSource = " on "
)

// count returns the command that counts a track's plays outside the update loop. It counts in
// gofi's history, and on the track's server where the source counts them.
//
// Parameters:
//   - run: runs the work outside the update loop, under the TUI's context.
//   - deps: what the plays are counted with.
//   - track: the track.
//
// Returns:
//   - tea.Cmd: the command, which delivers a countedMsg, or nil with nothing to count with.
func count(run ask.Run, deps Deps, track catalog.Track) tea.Cmd {
	var server func(ctx context.Context, track *catalog.Track) (catalog.PlayCount, error)

	if deps.Sources != nil {
		if src, ok := deps.Sources.ByKey(track.Source); ok {
			server = src.PlayCount
		}
	}

	if deps.History == nil && server == nil {
		return nil
	}

	return run(func(ctx context.Context) tea.Msg { return tally(ctx, deps.History, server, &track) })
}

// tally counts a track's plays in gofi's history and on its server. A count that fails is left
// out, and a track the server does not have counts nothing there.
//
// Parameters:
//   - ctx: bounds the counts.
//   - plays: gofi's history, or nil.
//   - server: the server's count of the track, or nil when its source counts none.
//   - track: the track.
//
// Returns:
//   - countedMsg: the counts.
func tally(
	ctx context.Context, plays History, server func(context.Context, *catalog.Track) (catalog.PlayCount, error),
	track *catalog.Track,
) countedMsg {
	counted := countedMsg{
		ref: track.Ref, server: catalog.PlayCount{Last: time.Time{}, Count: 0},
		gofi: catalog.PlayCount{Last: time.Time{}, Count: 0}, served: false,
	}

	if plays != nil {
		heard, err := plays.PlayCount(ctx, history.Key{Source: track.Source, Ref: track.Ref})
		if err == nil {
			counted.gofi = heard
		}
	}

	if server == nil {
		return counted
	}

	served, err := server(ctx, track)

	switch {
	case err == nil:
		counted.server, counted.served = served, true
	case errors.Is(err, source.ErrUnknownTrack):
		counted.served = true
	default:
		// A server that fails to answer leaves its count out.
	}

	return counted
}

// playRows returns the row that tells of a track's plays, such as 12 · 48 on Navidrome · last
// played yesterday. It gives gofi's count first and then the server's on its source, each where it
// is above 0. The last play is the later of the two where either knows one.
//
// A track never played has no row.
//
// Parameters:
//   - counted: the counts.
//   - sourceName: the name of the track's source.
//   - now: the time the last play is told against.
//
// Returns:
//   - []detailRow: the row, or nil.
func playRows(counted *countedMsg, sourceName string, now time.Time) []detailRow {
	if counted.gofi.Count == 0 && counted.server.Count == 0 {
		return nil
	}

	heard, served, last := "", "", ""

	if counted.gofi.Count > 0 {
		heard = format.Thousands(counted.gofi.Count)
	}

	if counted.served && counted.server.Count > 0 {
		served = format.Thousands(counted.server.Count) + onSource + sourceName
	}

	latest := counted.gofi.Last
	if counted.server.Last.After(latest) {
		latest = counted.server.Last
	}

	if !latest.IsZero() {
		last = lastPlayed + format.PlayedAgo(latest, now)
	}

	return []detailRow{{Label: playsLabel, Value: format.Join(heard, served, last)}}
}
