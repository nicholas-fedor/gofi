// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dispatch

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Deps is what the scrobbler uses of the world outside it.
type Deps struct {
	// Store holds the scrobble queue, the linked services, and the music servers.
	Store *store.Store
	// Settings holds the scrobble settings, read before each submission.
	Settings settings.Reader
	// Secrets holds the credential store of the running gofi. The scrobbler reads the credentials
	// from that store before each submission, so a store the TUI unlocks or switches to reaches the
	// scrobbler too.
	Secrets *secrets.Holder
	// HTTP sends the requests.
	HTTP *http.Client
	// Players holds the player of each source, whose reporter tells its music server of plays.
	Players *source.Registry
	// Log receives the failures.
	Log *zerolog.Logger
	// Report receives each of the scrobbler's reports without waiting, or is nil for a scrobbler
	// nothing shows.
	Report func(scrobble.Report)
	// Services are the scrobbling services the user may link.
	Services scrobble.Services
}

// mailbox hands the watch's events to the dispatcher. Posting never waits, since the events gather
// under the lock and a one-slot channel wakes the dispatcher.
type mailbox struct {
	// wake receives a value when events or the end arrive.
	wake chan struct{}
	// events holds the events not taken yet, in order.
	events []event
	// mu guards events and ended.
	mu sync.Mutex
	// ended reports whether the watch ended.
	ended bool
}

// Log keys.
const (
	// logService names the service a log line is about.
	logService = "service"
	// logPlays counts the plays a log line is about.
	logPlays = "plays"
)

// serverBatch is the most plays of a music server one read of the queue takes.
//
// A server hears of each play in a call of its own, and the batch only bounds the read.
const serverBatch = 50

// waitsForSecrets is the log message for a scrobbler that cannot open the secrets store at start.
const waitsForSecrets = "scrobbling to ListenBrainz and Last.fm waits for the secrets store"

// run reports plays until ctx is canceled or the controller stops. Plays that count and are
// still waiting to be queued when it stops are queued before it returns.
//
// Parameters:
//   - ctx: cancellation for the scrobbler.
//   - ctrl: the controller to watch.
//   - deps: the database, the settings, the secrets store, and the network.
//
// Returns:
//   - error: the subscription failure.
func run(ctx context.Context, ctrl playback.Subscriber, deps *Deps) error {
	states, err := ctrl.Subscribe(ctx)
	if err != nil {
		return fmt.Errorf("scrobble: %w", err)
	}

	box := newMailbox()

	var wg sync.WaitGroup

	wg.Go(func() { newDispatcher(deps).run(ctx, box) })

	watch(ctx, states, box)
	box.end()
	wg.Wait()

	return nil
}

// Start prepares a scrobbler and returns the function that runs it, for the player's wait group.
//
// Start itself runs before the TUI takes the terminal. When ListenBrainz or Last.fm is linked and
// the secrets holder cannot open its store without asking, Start opens the store through openNow,
// such as on the terminal gofi started on, and the holder keeps it.
//
// When that fails too, the scrobbler waits for the store. Once the TUI unlocks the secrets file in
// the same holder, the plays that waited go out.
//
// Parameters:
//   - ctx: bounds the preparation, and cancels the scrobbler.
//   - ctrl: the controller to watch.
//   - deps: the database, the settings, the secrets holder, the network, and the feed.
//   - openNow: opens the secrets store, asking for what it needs.
//
// Returns:
//   - func(): runs the scrobbler until ctx is canceled, and logs why it stopped if it failed.
func Start(ctx context.Context, ctrl playback.Subscriber, deps *Deps, openNow secrets.Opener) func() {
	unlock(ctx, deps, openNow)

	return func() {
		err := run(ctx, ctrl, deps)
		if err != nil {
			deps.Log.Warn().Err(err).Msg("scrobbling stopped")
		}
	}
}

// batch returns the most plays one submission to a service takes.
//
// Parameters:
//   - name: the service's name, or a music server's source key.
//
// Returns:
//   - int: the service's batch, or the music servers' for a source key.
func (d *Deps) batch(name string) int {
	service, ok := d.service(name)
	if !ok {
		return serverBatch
	}

	return service.Batch()
}

// service returns the scrobbling service with a name.
//
// Parameters:
//   - name: the service's name.
//
// Returns:
//   - scrobble.Service: the service.
//   - bool: whether a service has the name. It is false for the source key of a music server.
//
//nolint:ireturn // Each service has its own type.
func (d *Deps) service(name string) (scrobble.Service, bool) {
	service, err := d.Services.Named(name)

	return service, err == nil
}

// setting returns the setting that turns a service's submissions on and off.
//
// Parameters:
//   - name: the service's name, or a music server's source key.
//
// Returns:
//   - settings.Key[bool]: the service's setting, or the music servers' for a source key.
func (d *Deps) setting(name string) settings.Key[bool] {
	service, ok := d.service(name)
	if !ok {
		return settings.ScrobbleServers
	}

	return service.Setting()
}

// taking returns the names of the scrobbling services that take a track's plays, in the order of
// [Deps.Services].
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - []string: the services' names.
func (d *Deps) taking(track *scrobble.Track) []string {
	var names []string

	for _, service := range d.Services {
		if service.Takes(track) {
			names = append(names, service.Name())
		}
	}

	return names
}

// targets returns the services that take a track's plays, which are the scrobbling services that
// take it and then the track's own music server.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - []string: the services' names and the server's source key.
func (d *Deps) targets(track *scrobble.Track) []string {
	names := d.taking(track)

	if scrobble.IsServer(track.Source) && track.Ref != "" {
		names = append(names, track.Source)
	}

	return names
}

// newMailbox returns an empty mailbox.
//
// Returns:
//   - *mailbox: the mailbox.
func newMailbox() *mailbox {
	return &mailbox{wake: make(chan struct{}, 1), events: nil, mu: sync.Mutex{}, ended: false}
}

// end tells the dispatcher that no more events come.
func (m *mailbox) end() {
	m.mu.Lock()

	m.ended = true
	m.mu.Unlock()

	m.signal()
}

// post adds events for the dispatcher.
//
// Parameters:
//   - events: the events, in order.
func (m *mailbox) post(events []event) {
	m.mu.Lock()

	m.events = append(m.events, events...)
	m.mu.Unlock()

	m.signal()
}

// signal wakes the dispatcher without waiting.
func (m *mailbox) signal() {
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

// take returns the events posted since the last take.
//
// Returns:
//   - []event: the events, in order.
//   - bool: whether the watch ended.
func (m *mailbox) take() ([]event, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	events := m.events

	m.events = nil

	return events, m.ended
}

// watch turns snapshots into events until the subscription closes or ctx ends. It does no I/O, so
// it keeps up with every snapshot it gets.
//
// Parameters:
//   - ctx: cancellation for the watch.
//   - states: the subscription.
//   - box: receives the events.
func watch(ctx context.Context, states <-chan playback.State, box *mailbox) {
	var count counter

	for {
		select {
		case <-ctx.Done():
			return
		case st, ok := <-states:
			if !ok {
				return
			}

			events := count.observe(&st, time.Now())
			if len(events) > 0 {
				box.post(events)
			}
		}
	}
}

// unlock opens the secrets store through openNow when ListenBrainz or Last.fm is linked and the
// holder cannot open it without asking, as [Start] describes. A failure is logged, and the
// scrobbler then waits for the store.
//
// Parameters:
//   - ctx: bounds the query and the open.
//   - deps: the database, the secrets holder, and the log.
//   - openNow: opens the secrets store, asking for what it needs.
func unlock(ctx context.Context, deps *Deps, openNow secrets.Opener) {
	linked, err := scrobble.AnyLinked(ctx, deps.Store)
	if err != nil {
		deps.Log.Warn().Err(err).Msg(waitsForSecrets)

		return
	}

	if !linked {
		return
	}

	_, err = deps.Secrets.Open(ctx)
	if err == nil {
		return
	}

	held, err := openNow(ctx)
	if err != nil {
		deps.Log.Warn().Err(err).Msg(waitsForSecrets)

		return
	}

	deps.Secrets.Keep(held)
}
