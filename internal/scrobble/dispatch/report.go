// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dispatch

import (
	"context"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/scrobble/queue"
)

// tracker follows how the current play stands with ListenBrainz and Last.fm, for the reports.
type tracker struct {
	// at is when the play started.
	at time.Time
	// states maps each service that takes the play to how the play stands with it.
	states map[string]scrobble.PlayState
	// rows holds the ID of the play's queue row for each service it waits for.
	rows map[string]int64
	// stream is the stream title the play is for, or "" for a track.
	stream string
	// entry is the ID of the play's queue entry, or 0 before any play.
	entry uint64
}

// newTracker returns a tracker that follows no play yet.
//
// Returns:
//   - tracker: the tracker.
func newTracker() tracker {
	return tracker{
		at: time.Time{}, states: map[string]scrobble.PlayState{}, rows: map[string]int64{}, stream: "", entry: 0,
	}
}

// queued records that the play waits in the queue for a service, in the row with an ID.
//
// Parameters:
//   - service: the service.
//   - id: the row's ID.
func (t *tracker) queued(service string, id int64) {
	t.states[service], t.rows[service] = scrobble.PlayCounted, id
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
	t.states, t.rows = map[string]scrobble.PlayState{}, map[string]int64{}

	for _, service := range taking {
		t.states[service] = scrobble.PlayPlaying
	}
}

// settled records what became of the play's row in a submission to a service. The row was sent,
// refused permanently or put off. A submission without the play's row changes nothing.
//
// Parameters:
//   - service: the service.
//   - done: the plays the service recorded.
//   - dropped: the plays the service refused permanently.
//   - later: the plays to send again later.
func (t *tracker) settled(service string, done, dropped, later []queue.Entry) {
	id, ok := t.rows[service]
	if !ok {
		return
	}

	holds := func(plays []queue.Entry) bool {
		return slices.ContainsFunc(plays, func(play queue.Entry) bool { return play.ID == id })
	}

	switch {
	case holds(done):
		t.states[service] = scrobble.PlaySent
	case holds(dropped):
		t.states[service] = scrobble.PlayRefused
	case holds(later):
		t.states[service] = scrobble.PlayQueued
	default:
	}
}

// publish hands [Deps.Report] a report of the scrobbling services as they stand now. A dispatcher
// without it reports nothing. When the links or the queue cannot be read, nothing is
// reported. The next report tells.
//
// Parameters:
//   - ctx: bounds the reads.
func (d *dispatcher) publish(ctx context.Context) {
	if d.deps.Report == nil {
		return
	}

	statuses, err := scrobble.Statuses(ctx, d.deps.Store, d.deps.Services)
	if err != nil {
		d.deps.Log.Debug().Err(err).Msg("could not report how scrobbling stands")

		return
	}

	report := scrobble.Report{
		Stream: d.current.stream, Services: make([]scrobble.ServiceReport, 0, len(statuses)), Entry: d.current.entry,
	}

	for i := range statuses {
		service := statuses[i].Service
		if service == scrobble.Servers {
			continue
		}

		report.Services = append(report.Services, scrobble.ServiceReport{
			Service: service, Queued: statuses[i].Queued, Play: d.current.states[service],
			Linked: statuses[i].Linked, On: d.enabled(ctx, service), Failing: d.failing[service],
			Refused: statuses[i].Refused,
		})
	}

	d.deps.Report(report)
}
