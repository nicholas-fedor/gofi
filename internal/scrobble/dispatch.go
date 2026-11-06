// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"errors"
	"time"

	"github.com/nicholas-fedor/gofi/internal/settings"
)

// dispatcher does the scrobbler's I/O. It reports the plays that start and stop. It queues the
// plays that count and sends the queue.
type dispatcher struct {
	// deps reaches the database, the settings and the network.
	deps *Deps
	// queue is the scrobble queue.
	queue *queue
	// resolve finds each service's sender.
	resolve *resolver
	// failing holds the services whose failures were logged at Info since they last worked, so
	// a service that stays down is logged once.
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
		deps: deps, queue: &queue{db: deps.Store}, resolve: newResolver(deps), failing: map[string]bool{},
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
	on, err := settings.Get(ctx, d.deps.Settings, Setting(service))
	if err != nil {
		d.deps.Log.Debug().Err(err).Str(logService, service).Msg("could not read whether scrobbling is on")

		return false
	}

	return on
}

// enqueue queues a play that counts for each service that takes it and is on. ListenBrainz and
// Last.fm take it only when linked. It then follows the play as it waits there.
//
// Parameters:
//   - ctx: bounds the reads and writes.
//   - ev: the play's count event.
func (d *dispatcher) enqueue(ctx context.Context, ev *event) {
	now := time.Now()

	d.current.see(ev)

	for _, service := range targets(&ev.track) {
		if !d.enabled(ctx, service) {
			continue
		}

		if service == ListenBrainz || service == Lastfm {
			linked, err := d.resolve.linked(ctx, service)
			if err != nil || !linked {
				continue
			}
		}

		id, err := d.queue.add(ctx, service, ev, now)
		if err != nil {
			d.deps.Log.Warn().Err(err).Str(logService, service).Msg("could not queue a scrobble")

			continue
		}

		d.current.queued(service, id)
	}
}

// failed logs a service's failure. The first failure since the service last worked is logged at
// Info, and the ones after at Debug, so a service that stays down is logged once. A service that
// is not linked fails quietly.
//
// Parameters:
//   - service: the service.
//   - err: the failure.
func (d *dispatcher) failed(service string, err error) {
	if errors.Is(err, errNotLinked) {
		return
	}

	if d.failing[service] {
		d.deps.Log.Debug().Err(err).Str(logService, service).Msg("scrobbling still fails")

		return
	}

	d.failing[service] = true

	d.deps.Log.Info().Err(err).Str(logService, service).Msg("scrobbling failed, plays wait and go later")
}

// finish queues the plays that counted and wait in box, once ctx has ended. It has 5 seconds of
// its own for that. The rest of the events are dropped, because nothing reports them now.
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

// handle queues the plays that count among events and follows the plays that start, in order.
// It publishes how they stand. It then reports the starts and stops in order and sends the
// queue.
//
// Parameters:
//   - ctx: bounds the calls.
//   - events: the events, in order.
func (d *dispatcher) handle(ctx context.Context, events []event) {
	for i := range events {
		switch events[i].kind {
		case eventStarted:
			d.current.see(&events[i])
		case eventCounted:
			d.enqueue(ctx, &events[i])
		default:
		}
	}

	d.publish(ctx)

	for i := range events {
		switch events[i].kind {
		case eventStarted:
			d.report(ctx, &events[i], sender.playing)
		case eventStopped:
			d.report(ctx, &events[i], sender.stopped)
		default:
		}
	}

	d.flush(ctx)
}

// report tells each service that takes the play and is on that it started or stopped. Only a
// music server hears of a stop. Nothing is queued, since what plays now is soon out of date.
//
// Parameters:
//   - ctx: bounds the calls.
//   - ev: the event.
//   - call: the sender's method for the event.
func (d *dispatcher) report(ctx context.Context, ev *event, call func(sender, context.Context, *event) error) {
	for _, service := range targets(&ev.track) {
		if (ev.kind == eventStopped && !isServer(service)) || !d.enabled(ctx, service) {
			continue
		}

		send, err := d.resolve.sender(ctx, service)
		if err != nil {
			d.failed(service, err)

			continue
		}

		err = call(send, ctx, ev)
		if err != nil {
			d.deps.Log.Debug().Err(err).Str(logService, service).Msg("could not report what plays now")
		}
	}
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

// timer returns a channel that receives when the next queued play is due, or nil when none is
// queued. The timer is armed right after a flush. A play still due then cannot go yet, because
// its service is off or the queue could not be written. Such plays are looked at again after a
// minute, the first retry's wait, rather than at once, over and over. A play due later is looked
// at when it falls due.
//
// Parameters:
//   - ctx: bounds the query.
//
// Returns:
//   - <-chan [time.Time]: the channel, or nil.
//   - func(): stops the timer.
func (d *dispatcher) timer(ctx context.Context) (<-chan time.Time, func()) {
	next, ok, err := d.queue.next(ctx)
	if err != nil || !ok {
		return nil, func() {}
	}

	wait := time.Until(next)
	if wait <= 0 {
		wait = firstRetry
	}

	timer := time.NewTimer(wait)

	return timer.C, func() { timer.Stop() }
}

// targets returns the services that take a track's plays:
//   - ListenBrainz, for any track with an artist and a title.
//   - Last.fm, for those of them that are no radio stream.
//   - the track's own music server.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - []string: the services.
func targets(track *Track) []string {
	var services []string

	if track.Artist != "" && track.Title != "" {
		services = append(services, ListenBrainz)

		if !track.Radio {
			services = append(services, Lastfm)
		}
	}

	if isServer(track.Source) && track.Ref != "" {
		services = append(services, track.Source)
	}

	return services
}
