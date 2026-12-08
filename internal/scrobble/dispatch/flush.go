// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dispatch

import (
	"context"
	"errors"
	"time"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/scrobble/queue"
)

// flush drops the plays too old to send. Then it sends every service's due plays and publishes
// how the services stand after.
//
// Parameters:
//   - ctx: bounds the calls.
func (d *dispatcher) flush(ctx context.Context) {
	defer d.publish(ctx)

	now := time.Now()

	dropped, err := d.queue.Expire(ctx, now)
	if err != nil {
		d.deps.Log.Warn().Err(err).Msg("could not drop old scrobbles")
	}

	if dropped > 0 {
		d.deps.Log.Info().Int64(logPlays, dropped).Msg("dropped scrobbles older than 14 days")
	}

	services, err := d.queue.DueServices(ctx, now)
	if err != nil {
		d.deps.Log.Warn().Err(err).Msg("could not read the scrobble queue")

		return
	}

	for _, service := range services {
		d.send(ctx, service, now)
	}
}

// send sends a service's due plays, a batch at a time, until none is due or a batch fails. A
// service that is off keeps its plays waiting.
//
// Parameters:
//   - ctx: bounds the calls.
//   - service: the service.
//   - now: the current time.
func (d *dispatcher) send(ctx context.Context, service string, now time.Time) {
	if !d.enabled(ctx, service) {
		return
	}

	send, senderErr := d.resolve.sender(ctx, service)

	for {
		plays, err := d.queue.Due(ctx, service, now, d.deps.batch(service))
		if err != nil {
			d.deps.Log.Warn().Err(err).Msg("could not read the scrobble queue")

			return
		}

		if len(plays) == 0 {
			return
		}

		if senderErr != nil {
			d.settle(ctx, service, plays, nil, senderErr)

			return
		}

		outcomes, submitErr := send.Submit(ctx, asPlays(plays))
		if !d.settle(ctx, service, plays, outcomes, submitErr) {
			return
		}
	}
}

// settle removes the plays a submission sent or the service refused permanently. It puts the
// others off and records what became of the current play. Refused plays are logged once for the
// batch.
// dispatcher.failed logs a failure, and dispatcher.refused a refused sign-in.
//
// Parameters:
//   - ctx: bounds the writes.
//   - service: the service.
//   - plays: the plays the submission sent.
//   - outcomes: the outcome of each play, up to the failure.
//   - err: the submission's failure, which stands for the plays past the outcomes, or nil.
//
// Returns:
//   - bool: whether every play was sent or dropped and the queue was written, so the next batch
//     may go.
func (d *dispatcher) settle(
	ctx context.Context, service string, plays []queue.Entry, outcomes []scrobble.Outcome, err error,
) bool {
	done, dropped, later := split(plays, outcomes, err)
	d.current.settled(service, done, dropped, later)

	switch {
	case err == nil:
		delete(d.failing, service)
	case errors.Is(err, scrobble.ErrSignIn):
		d.refused(ctx, service, err)
	case !errors.Is(err, scrobble.ErrRejected):
		d.failed(service, err)
	default:
	}

	if len(dropped) > 0 {
		d.deps.Log.Info().Err(err).Str(logService, service).Int(logPlays, len(dropped)).
			Msg("dropped scrobbles the service refused")
	}

	writeErr := errors.Join(d.queue.Remove(ctx, append(done, dropped...)), d.queue.Retry(ctx, later, time.Now()))
	if writeErr != nil {
		d.deps.Log.Warn().Err(writeErr).Msg("could not update the scrobble queue")

		return false
	}

	return len(later) == 0
}

// split sorts the plays of a submission by what became of them. The plays past the outcomes
// share the submission's failure. They are dropped when the service refused them permanently,
// and put off otherwise.
//
// Parameters:
//   - plays: the plays the submission sent.
//   - outcomes: the outcome of each play, up to the failure.
//   - err: the submission's failure, or nil.
//
// Returns:
//   - done: the plays the service recorded.
//   - dropped: the plays the service refused permanently.
//   - later: the plays to send again later.
//
//nolint:nonamedreturns // Same-type returns need names.
func split(plays []queue.Entry, outcomes []scrobble.Outcome, err error) (done, dropped, later []queue.Entry) {
	for i, result := range outcomes {
		switch result {
		case scrobble.OutcomeSent:
			done = append(done, plays[i])
		case scrobble.OutcomeDropped:
			dropped = append(dropped, plays[i])
		default:
			later = append(later, plays[i])
		}
	}

	rest := plays[len(outcomes):]

	if errors.Is(err, scrobble.ErrRejected) {
		return done, append(dropped, rest...), later
	}

	return done, dropped, append(later, rest...)
}

// asPlays returns the plays of queue entries, as a sender takes them. Each track has what the
// queue keeps of it, with the service's own Ref for a server.
//
// Parameters:
//   - entries: the entries.
//
// Returns:
//   - []scrobble.Play: the plays, in the order of the entries.
func asPlays(entries []queue.Entry) []scrobble.Play {
	plays := make([]scrobble.Play, 0, len(entries))
	for i := range entries {
		plays = append(plays, scrobble.Play{At: entries[i].At, Track: scrobble.Track{
			Source: "", Ref: entries[i].Ref, Artist: entries[i].Artist, Title: entries[i].Title,
			Album: entries[i].Album, Length: entries[i].Length, Radio: false,
		}})
	}

	return plays
}
