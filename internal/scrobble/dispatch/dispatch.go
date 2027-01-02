// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dispatch

import (
	"context"
	"errors"
	"time"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/scrobble/queue"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// dispatcher does the scrobbler's I/O, and reports the plays that start and stop. It queues the
// plays that count and sends the queue.
type dispatcher struct {
	// deps reaches the database, the settings, and the network.
	deps *Deps
	// queue is the scrobble queue.
	queue *queue.Queue
	// resolve finds each service's sender.
	resolve *resolver
	// failing holds the services whose failures were logged at Info since they last worked, so a
	// service that stays down is logged once.
	failing map[string]bool
	// current follows how the current play stands with each service, for the feed.
	current tracker
}

// finishTimeout bounds queuing the last plays once the scrobbler stops.
const finishTimeout = 5 * time.Second

// newDispatcher returns a dispatcher.
//
// Parameters:
//   - deps: the scrobbler's dependencies.
//
// Returns:
//   - *dispatcher: the dispatcher.
func newDispatcher(deps *Deps) *dispatcher {
	return &dispatcher{
		deps: deps, queue: queue.New(deps.Store), resolve: newResolver(deps), failing: map[string]bool{},
		current: newTracker(),
	}
}

// enabled reports whether the setting of a service is on. A setting that cannot be read
// counts as off.
//
// Parameters:
//   - ctx: bounds the read.
//   - service: the service.
//
// Returns:
//   - bool: whether the service is on.
func (d *dispatcher) enabled(ctx context.Context, service string) bool {
	on, err := settings.Get(ctx, d.deps.Settings, d.deps.setting(service))
	if err != nil {
		d.deps.Log.Debug().Err(err).Str(logService, service).Msg("could not read whether scrobbling is on")

		return false
	}

	return on
}

// enqueue queues a play that counts for the services that take it and are on. A scrobbling service
// takes it only when linked, and then follows the play as it waits there.
//
// Parameters:
//   - ctx: bounds the reads and writes.
//   - ev: the play's count event.
func (d *dispatcher) enqueue(ctx context.Context, ev *event) {
	now := time.Now()

	d.current.see(ev, d.deps.taking(&ev.track))

	for _, service := range d.deps.targets(&ev.track) {
		if !d.enabled(ctx, service) {
			continue
		}

		if !scrobble.IsServer(service) {
			state, err := scrobble.LinkOf(ctx, d.deps.Store, service)
			if err != nil || state == scrobble.LinkNone {
				continue
			}
		}

		id, err := d.queue.Add(ctx, &queue.Entry{
			At: ev.at, Service: service, Artist: ev.track.Artist, Title: ev.track.Title, Album: ev.track.Album,
			Ref: ev.track.Ref, Length: ev.track.Length, ID: 0, Revision: ev.revision, Attempts: 0,
		}, now)
		if err != nil {
			d.deps.Log.Warn().Err(err).Str(logService, service).Msg("could not queue a scrobble")

			continue
		}

		d.current.queued(service, id)
	}
}

// failed logs a service's failure.
//
// The first failure since the service last worked is logged at Info, and the ones after at Debug,
// so a service that stays down is logged once. The failure of a service that is not linked, or that
// waits for a new sign-in, is not logged.
//
// Parameters:
//   - service: the service.
//   - err: the failure.
func (d *dispatcher) failed(service string, err error) {
	if errors.Is(err, errNotLinked) || errors.Is(err, errPaused) {
		return
	}

	if d.failing[service] {
		d.deps.Log.Debug().Err(err).Str(logService, service).Msg("scrobbling still fails")

		return
	}

	d.failing[service] = true

	d.deps.Log.Info().Err(err).Str(logService, service).Msg("scrobbling failed, plays wait and go later")
}

// finish queues the plays that counted and wait in box, once ctx has ended, taking up to 5 seconds
// of its own. The rest of the events are dropped, because nothing reports them now.
//
// Parameters:
//   - ctx: the dispatcher's context, which has ended.
//   - box: the watch's events.
func (d *dispatcher) finish(ctx context.Context, box *mailbox) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), finishTimeout)
	defer cancel()

	events, _ := box.take()

	for i := range events {
		if events[i].kind == eventCounted {
			d.enqueue(ctx, &events[i])
		}
	}
}

// handle queues the plays that count among events and follows the plays that start, in order, and
// publishes how they stand. It then reports the starts and stops in order, and sends the queue.
//
// Parameters:
//   - ctx: bounds the calls.
//   - events: the events, in order.
func (d *dispatcher) handle(ctx context.Context, events []event) {
	for i := range events {
		switch events[i].kind {
		case eventStarted:
			d.current.see(&events[i], d.deps.taking(&events[i].track))
		case eventCounted:
			d.enqueue(ctx, &events[i])
		default:
		}
	}

	d.publish(ctx)

	for i := range events {
		switch events[i].kind {
		case eventStarted:
			d.playing(ctx, &events[i])
		case eventStopped:
			d.stopped(ctx, &events[i])
		default:
		}
	}

	d.flush(ctx)
}

// playing tells each service that takes the play and is on that it started. It queues nothing,
// since what plays now is soon out of date.
//
// Parameters:
//   - ctx: bounds the calls.
//   - ev: the play's start.
func (d *dispatcher) playing(ctx context.Context, ev *event) {
	play := scrobble.Play{At: ev.at, Track: ev.track, Revision: ev.revision}

	for _, service := range d.deps.targets(&ev.track) {
		if !d.enabled(ctx, service) {
			continue
		}

		send, err := d.resolve.sender(ctx, service)
		if err != nil {
			d.failed(service, err)

			continue
		}

		err = send.Playing(ctx, &play)

		switch {
		case errors.Is(err, scrobble.ErrSignIn):
			d.refused(ctx, service, err)
		case err != nil:
			d.deps.Log.Debug().Err(err).Str(logService, service).Msg("could not report what plays now")
		default:
		}
	}
}

// refused records that a service refused the sign-in, and logs it once, since gofi calls the
// service no more until a new login. The service's plays remain in the queue.
//
// Parameters:
//   - ctx: bounds the write.
//   - service: the service.
//   - err: the refusal.
func (d *dispatcher) refused(ctx context.Context, service string, err error) {
	delete(d.failing, service)

	writeErr := scrobble.RefuseLink(ctx, d.deps.Store, service)
	if writeErr != nil {
		d.deps.Log.Warn().Err(writeErr).Str(logService, service).Msg("could not record a refused sign-in")
	}

	d.deps.Log.Info().Err(err).Str(logService, service).
		Msg("the service refused the sign-in, plays wait for a new sign-in")
}

// run publishes how the services stand and sends the plays waiting from before. Then it handles
// the events box receives and sends the queue whenever a play is due. It runs until the watch
// ends or ctx is canceled.
//
// Parameters:
//   - ctx: cancellation for the dispatcher.
//   - box: the watch's events.
func (d *dispatcher) run(ctx context.Context, box *mailbox) {
	d.publish(ctx)
	d.flush(ctx)

	for {
		due, stop := d.timer(ctx)

		select {
		case <-ctx.Done():
			stop()
			d.finish(ctx, box)

			return
		case <-box.wake:
			stop()

			if ctx.Err() != nil {
				d.finish(ctx, box)

				return
			}

			events, ended := box.take()
			d.handle(ctx, events)

			if ended {
				return
			}
		case <-due:
			d.flush(ctx)
		}
	}
}

// stopped tells the play's own music server, when it is on, that the play stopped. Only a music
// server hears of a stop.
//
// Parameters:
//   - ctx: bounds the calls.
//   - ev: the play's end.
func (d *dispatcher) stopped(ctx context.Context, ev *event) {
	key := ev.track.Source
	if !scrobble.IsServer(key) || ev.track.Ref == "" || !d.enabled(ctx, key) {
		return
	}

	send, err := d.resolve.server(ctx, key)
	if err != nil {
		d.failed(key, err)

		return
	}

	err = send.stopped(ctx, &scrobble.Play{At: ev.at, Track: ev.track, Revision: ev.revision}, ev.position)
	if err != nil {
		d.deps.Log.Debug().Err(err).Str(logService, key).Msg("could not report what plays now")
	}
}

// timer returns a channel that receives when the next queued play is due, or nil when none is
// queued.
//
// The timer is armed right after a flush. A play still due then cannot go yet, because its service
// is off or the queue could not be written.
//
// Such plays are looked at again after a minute, the wait before a first retry, rather than at once
// over and over. A play due later is looked at when it falls due.
//
// Parameters:
//   - ctx: bounds the query.
//
// Returns:
//   - <-chan [time.Time]: the channel, or nil.
//   - func(): stops the timer.
func (d *dispatcher) timer(ctx context.Context) (<-chan time.Time, func()) {
	next, ok, err := d.queue.Next(ctx)
	if err != nil || !ok {
		return nil, func() {}
	}

	wait := time.Until(next)
	if wait <= 0 {
		wait = queue.FirstRetry
	}

	timer := time.NewTimer(wait)

	return timer.C, func() { timer.Stop() }
}
