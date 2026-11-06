// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"slices"
	"time"
)

// PlayState is how the current play stands with one service.
type PlayState int

// Report is what the scrobbler says of ListenBrainz and Last.fm, for the TUI to show. It says
// whether each is linked and on and how the current play stands with it. It counts the plays that
// wait for each. It holds no account name and no credential.
type Report struct {
	// Stream is the stream title the current play is for, or "" for a track.
	Stream string
	// Services holds ListenBrainz, then Last.fm.
	Services []ServiceReport
	// Entry is the ID of the queue entry of the current play, or 0 before any play.
	Entry uint64
}

// ServiceReport is how one service stands.
type ServiceReport struct {
	// Service names the service: [ListenBrainz] or [Lastfm].
	Service string
	// Queued counts the plays waiting for the service.
	Queued int
	// Play is how the current play stands with the service.
	Play PlayState
	// Linked reports whether the service is linked.
	Linked bool
	// On reports whether the service's setting is on.
	On bool
	// Failing reports whether the service's calls have failed since it last took a submission.
	Failing bool
	// Refused reports whether the service refused the sign-in, so it waits for the user to sign
	// in again.
	Refused bool
}

// Feed hands the scrobbler's reports to one reader. It holds the latest report only: a new
// report replaces the one the reader has not taken yet, so publishing never waits.
type Feed struct {
	// reports holds the latest report the reader has not taken.
	reports chan Report
}

// tracker follows how the current play stands with ListenBrainz and Last.fm, for the reports.
type tracker struct {
	// at is when the play started.
	at time.Time
	// states holds how the play stands with each service that takes it.
	states map[string]PlayState
	// rows holds the ID of the play's queue row for each service it waits for.
	rows map[string]int64
	// stream is the stream title the play is for, or "" for a track.
	stream string
	// entry is the ID of the play's queue entry, or 0 before any play.
	entry uint64
}

// How a play stands with a service.
const (
	// PlayNone is no play, or a play the service does not take.
	PlayNone PlayState = iota
	// PlayPlaying is a play that has not counted yet.
	PlayPlaying
	// PlayCounted is a play that counted and goes out now.
	PlayCounted
	// PlaySent is a play the service recorded.
	PlaySent
	// PlayQueued is a play whose submission failed, which waits to go later.
	PlayQueued
	// PlayRefused is a play the service refused for good.
	PlayRefused
)

// NewFeed returns a feed that holds no report yet.
//
// Returns:
//   - *Feed: the feed.
func NewFeed() *Feed {
	return &Feed{reports: make(chan Report, 1)}
}

// Reports returns the channel that holds the latest report. It is never closed.
//
// Returns:
//   - <-chan Report: the reports.
func (f *Feed) Reports() <-chan Report {
	return f.reports
}

// publish replaces the report the reader has not taken with report. Only the dispatcher
// publishes, so after the drain there is room, and the send never waits.
//
// Parameters:
//   - report: the new report.
func (f *Feed) publish(report Report) {
	select {
	case <-f.reports:
	default:
	}

	f.reports <- report
}

// newTracker returns a tracker that follows no play yet.
//
// Returns:
//   - tracker: the tracker.
func newTracker() tracker {
	return tracker{at: time.Time{}, states: map[string]PlayState{}, rows: map[string]int64{}, stream: "", entry: 0}
}

// queued records that the play waits in the queue for service, in the row with the ID id.
//
// Parameters:
//   - service: the service.
//   - id: the row's ID.
func (t *tracker) queued(service string, id int64) {
	t.states[service], t.rows[service] = PlayCounted, id
}

// see follows the play of an event. Another play than the one followed starts afresh, playing
// for each scrobbling service that takes it. A play that plays again after a stop keeps how it
// stands.
//
// Parameters:
//   - ev: the event.
//   - taking: the names of the scrobbling services that take the play.
func (t *tracker) see(ev *event, taking []string) {
	if ev.entry == t.entry && ev.stream == t.stream && ev.at.Equal(t.at) {
		return
	}

	t.at, t.stream, t.entry = ev.at, ev.stream, ev.entry
	t.states, t.rows = map[string]PlayState{}, map[string]int64{}

	for _, service := range taking {
		t.states[service] = PlayPlaying
	}
}

// settled records what became of the play's row in a submission to service: sent, refused for
// good, or put off. A submission without the play's row changes nothing.
//
// Parameters:
//   - service: the service.
//   - done: the plays the service recorded.
//   - dropped: the plays the service refused for good.
//   - later: the plays to send again later.
func (t *tracker) settled(service string, done, dropped, later []row) {
	id, ok := t.rows[service]
	if !ok {
		return
	}

	holds := func(plays []row) bool {
		return slices.ContainsFunc(plays, func(play row) bool { return play.id == id })
	}

	switch {
	case holds(done):
		t.states[service] = PlaySent
	case holds(dropped):
		t.states[service] = PlayRefused
	case holds(later):
		t.states[service] = PlayQueued
	default:
	}
}

// publish hands the feed a report of the scrobbling services as they stand now. A dispatcher
// without a feed reports nothing. When the links or the queue cannot be read, nothing is
// reported. The next report tells.
//
// Parameters:
//   - ctx: bounds the reads.
func (d *dispatcher) publish(ctx context.Context) {
	if d.deps.Feed == nil {
		return
	}

	statuses, err := Statuses(ctx, d.deps.Store, d.deps.Services)
	if err != nil {
		d.deps.Log.Debug().Err(err).Msg("could not report how scrobbling stands")

		return
	}

	report := Report{
		Stream: d.current.stream, Services: make([]ServiceReport, 0, len(statuses)), Entry: d.current.entry,
	}

	for i := range statuses {
		service := statuses[i].Service
		if service == Servers {
			continue
		}

		report.Services = append(report.Services, ServiceReport{
			Service: service, Queued: statuses[i].Queued, Play: d.current.states[service],
			Linked: statuses[i].Linked, On: d.enabled(ctx, service), Failing: d.failing[service],
			Refused: statuses[i].Refused,
		})
	}

	d.deps.Feed.publish(report)
}
