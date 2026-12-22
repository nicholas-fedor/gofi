// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dispatch

import (
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/lastfmtest"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/scrobble/queue"
)

// reports records the reports a dispatcher hands over.
type reports struct {
	// got holds the reports, in order.
	got []scrobble.Report
	// mu guards got.
	mu sync.Mutex
}

// add records a report.
//
// Parameters:
//   - report: the report.
func (r *reports) add(report scrobble.Report) {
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
//   - scrobble.Report: the report.
func (r *reports) latest(t *testing.T) scrobble.Report {
	t.Helper()

	r.mu.Lock()
	defer r.mu.Unlock()

	if len(r.got) == 0 {
		require.Fail(t, "no report")

		return scrobble.Report{Stream: "", Services: nil, Entry: 0}
	}

	return r.got[len(r.got)-1]
}

// playsOf returns how the play stands with each service a report names.
//
// Parameters:
//   - report: the report.
//
// Returns:
//   - map[string]scrobble.PlayState: the states by service.
func playsOf(report *scrobble.Report) map[string]scrobble.PlayState {
	plays := map[string]scrobble.PlayState{}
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
//   - a submission sends, refuses, or puts off only the play's own row.
func TestTracker(t *testing.T) {
	t.Parallel()

	at := time.Now()
	track := newTracker()
	first := playEvent(eventStarted, 1, at)

	track.see(&first, []string{scrobble.ListenBrainz, scrobble.Lastfm})
	assert.Equal(t, map[string]scrobble.PlayState{scrobble.ListenBrainz: scrobble.PlayPlaying, scrobble.Lastfm: scrobble.PlayPlaying}, track.states)

	track.queued(scrobble.ListenBrainz, 10)
	track.queued(scrobble.Lastfm, 11)
	track.settled(scrobble.ListenBrainz, []queue.Entry{queueEntry(scrobble.ListenBrainz, at, 9, 0)}, nil, nil)
	assert.Equal(t, scrobble.PlayCounted, track.states[scrobble.ListenBrainz], "another play's row")

	track.settled(scrobble.ListenBrainz, []queue.Entry{queueEntry(scrobble.ListenBrainz, at, 10, 0)}, nil, nil)
	track.settled(scrobble.Lastfm, nil, nil, []queue.Entry{queueEntry(scrobble.Lastfm, at, 11, 0)})
	track.settled("subsonic:3", nil, nil, nil)
	assert.Equal(t, map[string]scrobble.PlayState{scrobble.ListenBrainz: scrobble.PlaySent, scrobble.Lastfm: scrobble.PlayQueued}, track.states)

	again := playEvent(eventStarted, 1, at)
	track.see(&again, []string{scrobble.ListenBrainz, scrobble.Lastfm})
	track.settled(scrobble.Lastfm, nil, []queue.Entry{queueEntry(scrobble.Lastfm, at, 11, 1)}, nil)
	assert.Equal(t, map[string]scrobble.PlayState{scrobble.ListenBrainz: scrobble.PlaySent, scrobble.Lastfm: scrobble.PlayRefused}, track.states,
		"a play that plays again after a stop")

	radio := event{at: at, track: scrobble.Track{
		Source: "radio", Ref: "https://radio", Artist: "Bonobo", Title: "Kiara", Album: "", Length: 0, Radio: true,
	}, stream: "Bonobo - Kiara", position: 0, entry: 1, kind: eventStarted}

	track.see(&radio, []string{scrobble.ListenBrainz})
	assert.Equal(t, map[string]scrobble.PlayState{scrobble.ListenBrainz: scrobble.PlayPlaying}, track.states, "a title on a stream")
	assert.Equal(t, "Bonobo - Kiara", track.stream)
	assert.Empty(t, track.rows)
}

// TestDispatcherReports covers the reports through plays' lives:
//   - both services linked and on, with nothing playing.
//   - a play that starts and is sent to both.
//   - one that plays again after a stop and is still reported as sent.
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
	assert.Equal(t, scrobble.ServiceReport{
		Service: scrobble.ListenBrainz, Queued: 0, Play: scrobble.PlayNone, Linked: true, On: true, Failing: false, Refused: false,
	}, report.Services[0])
	assert.Equal(t, scrobble.Lastfm, report.Services[1].Service)

	at := time.Now()

	d.handle(ctx, []event{playEvent(eventStarted, 7, at)})
	d.handle(ctx, []event{playEvent(eventCounted, 7, at)})
	d.handle(ctx, []event{playEvent(eventStopped, 7, at), playEvent(eventStarted, 7, at)})

	report = got.latest(t)
	assert.Equal(t, uint64(7), report.Entry)
	assert.Equal(t, map[string]scrobble.PlayState{scrobble.ListenBrainz: scrobble.PlaySent, scrobble.Lastfm: scrobble.PlaySent}, playsOf(&report))

	d.handle(ctx, []event{playEvent(eventStarted, 8, at.Add(time.Minute))})
	assert.Equal(t, map[string]scrobble.PlayState{scrobble.ListenBrainz: scrobble.PlayPlaying, scrobble.Lastfm: scrobble.PlayPlaying}, playsOf(new(got.latest(t))))

	lb.Fail(http.StatusServiceUnavailable)
	d.handle(ctx, []event{playEvent(eventCounted, 8, at.Add(time.Minute))})

	report = got.latest(t)
	assert.Equal(t, map[string]scrobble.PlayState{scrobble.ListenBrainz: scrobble.PlayQueued, scrobble.Lastfm: scrobble.PlaySent}, playsOf(&report))
	assert.Equal(t, scrobble.ServiceReport{
		Service: scrobble.ListenBrainz, Queued: 1, Play: scrobble.PlayQueued, Linked: true, On: true, Failing: true, Refused: false,
	}, report.Services[0])

	lb.Fail(http.StatusBadRequest)
	fm.Ignore(lastfmtest.IgnoredTooOld)
	d.handle(ctx, []event{playEvent(eventCounted, 9, at.Add(2*time.Minute))})
	assert.Equal(t, map[string]scrobble.PlayState{scrobble.ListenBrainz: scrobble.PlayRefused, scrobble.Lastfm: scrobble.PlayRefused}, playsOf(new(got.latest(t))))

	d.handle(ctx, []event{playEvent(eventCounted, 10, at.Add(3*time.Minute)), playEvent(eventStarted, 11, at)})

	report = got.latest(t)
	assert.Equal(t, uint64(11), report.Entry, "the play that started last")
	assert.Equal(t, map[string]scrobble.PlayState{scrobble.ListenBrainz: scrobble.PlayPlaying, scrobble.Lastfm: scrobble.PlayPlaying}, playsOf(&report))
}
