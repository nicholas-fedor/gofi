// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm"
)

// reports records the reports a dispatcher hands over.
type reports struct {
	// got holds the reports, in order.
	got []Report
	// mu guards got.
	mu sync.Mutex
}

// add records a report.
//
// Parameters:
//   - report: the report.
func (r *reports) add(report Report) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.got = append(r.got, report)
}

// latest returns the last report, and fails the test when there is none.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - Report: the report.
func (r *reports) latest(t *testing.T) Report {
	t.Helper()

	r.mu.Lock()
	defer r.mu.Unlock()

	if len(r.got) == 0 {
		require.Fail(t, "no report")

		return Report{Stream: "", Services: nil, Entry: 0}
	}

	return r.got[len(r.got)-1]
}

// playsOf returns how the play stands with each service a report names.
//
// Parameters:
//   - report: the report.
//
// Returns:
//   - map[string]PlayState: the states by service.
func playsOf(report *Report) map[string]PlayState {
	plays := map[string]PlayState{}
	for _, service := range report.Services {
		plays[service.Service] = service.Play
	}

	return plays
}

// playEvent returns an event of a play of angel on a queue entry.
//
// Parameters:
//   - kind: what happened.
//   - entry: the queue entry's ID.
//   - at: when the play started.
//
// Returns:
//   - event: the event.
func playEvent(kind eventKind, entry uint64, at time.Time) event {
	return event{at: at, track: angel, stream: "", position: 0, entry: entry, kind: kind}
}

// TestTracker covers how the tracker follows a play:
//   - a new play plays for ListenBrainz and Last.fm.
//   - a live stream's title plays for ListenBrainz only.
//   - a play that plays again after a stop keeps how it stands.
//   - a submission sends, refuses or puts off only the play's own row.
func TestTracker(t *testing.T) {
	t.Parallel()

	at := time.Now()
	track := newTracker()
	first := playEvent(eventStarted, 1, at)

	track.see(&first, []string{ListenBrainz, Lastfm})
	assert.Equal(t, map[string]PlayState{ListenBrainz: PlayPlaying, Lastfm: PlayPlaying}, track.states)

	track.queued(ListenBrainz, 10)
	track.queued(Lastfm, 11)
	track.settled(ListenBrainz, []row{{at: at, track: angel, service: ListenBrainz, id: 9, attempts: 0}}, nil, nil)
	assert.Equal(t, PlayCounted, track.states[ListenBrainz], "another play's row")

	track.settled(ListenBrainz, []row{{at: at, track: angel, service: ListenBrainz, id: 10, attempts: 0}}, nil, nil)
	track.settled(Lastfm, nil, nil, []row{{at: at, track: angel, service: Lastfm, id: 11, attempts: 0}})
	track.settled("subsonic:3", nil, nil, nil)
	assert.Equal(t, map[string]PlayState{ListenBrainz: PlaySent, Lastfm: PlayQueued}, track.states)

	again := playEvent(eventStarted, 1, at)
	track.see(&again, []string{ListenBrainz, Lastfm})
	track.settled(Lastfm, nil, []row{{at: at, track: angel, service: Lastfm, id: 11, attempts: 1}}, nil)
	assert.Equal(t, map[string]PlayState{ListenBrainz: PlaySent, Lastfm: PlayRefused}, track.states,
		"a play that plays again after a stop")

	radio := event{at: at, track: Track{
		Source: "radio", Ref: "https://radio", Artist: "Bonobo", Title: "Kiara", Album: "", Length: 0, Radio: true,
	}, stream: "Bonobo - Kiara", position: 0, entry: 1, kind: eventStarted}

	track.see(&radio, []string{ListenBrainz})
	assert.Equal(t, map[string]PlayState{ListenBrainz: PlayPlaying}, track.states, "a title on a stream")
	assert.Equal(t, "Bonobo - Kiara", track.stream)
	assert.Empty(t, track.rows)
}

// TestDispatcherReports covers the reports through plays' lives:
//   - both services linked and on, with nothing playing.
//   - a play that starts and is sent to both.
//   - one that plays again after a stop and stays sent.
//   - one that ListenBrainz fails and queues while Last.fm records it.
//   - one ListenBrainz refuses.
//   - a batch in which a play counts and the next starts, which the report follows.
func TestDispatcherReports(t *testing.T) {
	t.Parallel()

	lb, fm := fakes(t)
	r := newRig(t, lb, fm)
	got := &reports{got: nil, mu: sync.Mutex{}}
	r.deps.Report = got.add
	d := newDispatcher(r.deps)
	ctx := t.Context()

	d.publish(ctx)

	report := got.latest(t)
	require.Len(t, report.Services, 2)
	assert.Equal(t, ServiceReport{
		Service: ListenBrainz, Queued: 0, Play: PlayNone, Linked: true, On: true, Failing: false, Refused: false,
	}, report.Services[0])
	assert.Equal(t, Lastfm, report.Services[1].Service)

	at := time.Now()

	d.handle(ctx, []event{playEvent(eventStarted, 7, at)})
	d.handle(ctx, []event{playEvent(eventCounted, 7, at)})
	d.handle(ctx, []event{playEvent(eventStopped, 7, at), playEvent(eventStarted, 7, at)})

	report = got.latest(t)
	assert.Equal(t, uint64(7), report.Entry)
	assert.Equal(t, map[string]PlayState{ListenBrainz: PlaySent, Lastfm: PlaySent}, playsOf(&report))

	d.handle(ctx, []event{playEvent(eventStarted, 8, at.Add(time.Minute))})
	assert.Equal(t, map[string]PlayState{ListenBrainz: PlayPlaying, Lastfm: PlayPlaying}, playsOf(new(got.latest(t))))

	lb.Fail(http.StatusServiceUnavailable)
	d.handle(ctx, []event{playEvent(eventCounted, 8, at.Add(time.Minute))})

	report = got.latest(t)
	assert.Equal(t, map[string]PlayState{ListenBrainz: PlayQueued, Lastfm: PlaySent}, playsOf(&report))
	assert.Equal(t, ServiceReport{
		Service: ListenBrainz, Queued: 1, Play: PlayQueued, Linked: true, On: true, Failing: true, Refused: false,
	}, report.Services[0])

	lb.Fail(http.StatusBadRequest)
	fm.Ignore(lastfm.IgnoredTooOld)
	d.handle(ctx, []event{playEvent(eventCounted, 9, at.Add(2*time.Minute))})
	assert.Equal(t, map[string]PlayState{ListenBrainz: PlayRefused, Lastfm: PlayRefused}, playsOf(new(got.latest(t))))

	d.handle(ctx, []event{playEvent(eventCounted, 10, at.Add(3*time.Minute)), playEvent(eventStarted, 11, at)})

	report = got.latest(t)
	assert.Equal(t, uint64(11), report.Entry, "the play that started last")
	assert.Equal(t, map[string]PlayState{ListenBrainz: PlayPlaying, Lastfm: PlayPlaying}, playsOf(&report))
}
