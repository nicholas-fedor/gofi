// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package watch

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// outcome is what one rescan found.
type outcome struct {
	// err is the rescan's failure, or nil.
	err error
	// missing are the music folders the rescan reported as missing.
	missing []string
}

// loop is the state of one [Watcher.Run], which only the goroutine of Run uses. Rescans run on
// a goroutine of their own, one at a time. The loop goes on taking in changes meanwhile.
type loop struct {
	// fs is the notifier the folders are watched through, or nil until it is opened or when it
	// could not be.
	fs notifier
	// w is the watcher, with its indexer, settings and timing.
	w *Watcher
	// watched holds the music folder of each watched folder, by the watched folder's path.
	watched map[string]string
	// polled holds the music folders checked on a timer rather than watched.
	polled map[string]bool
	// missing is the set of polled music folders a scan reported as missing, which a check looks
	// into before it rescans them.
	missing map[string]bool
	// timer fires when the pending rescan is due.
	timer *time.Timer
	// ticker fires the checks of the polled folders, or is nil while none is polled.
	ticker *time.Ticker
	// done receives the outcome of the rescan that runs. It has room for the outcome of the one
	// rescan that runs at a time. The rescan then never waits to send its outcome.
	done chan outcome
	// changes receives a value after each change of the settings, or is nil once it closed.
	changes <-chan struct{}
	// pending is what changed since the last rescan started.
	pending batch
	// plan is what the settings ask.
	plan plan
	// reported is the status last reported.
	reported source.WatchStatus
	// scans tracks the rescan goroutine.
	scans sync.WaitGroup
	// tickEvery is the interval the ticker runs at, or 0 while it is stopped.
	tickEvery time.Duration
	// running reports whether a rescan runs.
	running bool
	// announced reports whether a status was reported yet.
	announced bool
	// opened reports whether opening the notifier was tried, so a failure is logged once.
	opened bool
	// limitLogged reports whether the watch limit was logged, which is logged once.
	limitLogged bool
}

// newLoop returns the state of a run of w with nothing watched, nothing pending and the timer
// stopped.
//
// Parameters:
//   - w: the watcher.
//   - changes: the settings' change signal.
//
// Returns:
//   - *loop: the state.
func newLoop(w *Watcher, changes <-chan struct{}) *loop {
	timer := time.NewTimer(time.Hour)
	timer.Stop()

	return &loop{
		w: w, fs: nil, watched: map[string]string{}, polled: map[string]bool{}, missing: map[string]bool{},
		timer: timer, ticker: nil, done: make(chan outcome, 1), changes: changes, pending: newBatch(),
		plan: plan{roots: nil, poll: 0, watch: false}, scans: sync.WaitGroup{}, tickEvery: 0,
		reported: source.WatchStatus{Folders: nil, PollEvery: 0, Watching: false, Missing: false},
		running:  false, announced: false,
		opened: false, limitLogged: false,
	}
}

// arm sets the timer to fire when the pending rescan is due, at once when it is due already.
func (l *loop) arm() {
	l.timer.Reset(max(time.Until(l.pending.due), 0))
}

// errs returns the notifier's failures, or nil while there is no notifier.
//
// Returns:
//   - <-chan error: the failures.
func (l *loop) errs() <-chan error {
	if l.fs == nil {
		return nil
	}

	return l.fs.Errors()
}

// events returns the notifier's changes, or nil while there is no notifier.
//
// Returns:
//   - <-chan [fsnotify.Event]: the changes.
func (l *loop) events() <-chan fsnotify.Event {
	if l.fs == nil {
		return nil
	}

	return l.fs.Events()
}

// finished takes in the outcome of the rescan that ran. Its failure is logged. The music
// folders it reported as missing are checked on a timer until they hold files again. The timer is
// armed for what changed meanwhile.
//
// Parameters:
//   - out: the rescan's outcome.
func (l *loop) finished(out outcome) {
	l.running = false

	if out.err != nil && !errors.Is(out.err, context.Canceled) {
		l.w.log.Warn().Err(out.err).Msg("could not rescan the music folders")
	}

	for _, root := range out.missing {
		l.lose(root)
	}

	if !l.pending.empty() {
		l.arm()
	}
}

// fire starts the pending rescan. While one runs, it starts nothing, and the timer is armed
// again once that rescan ends.
//
// Parameters:
//   - ctx: stops the rescan.
func (l *loop) fire(ctx context.Context) {
	if l.running || l.pending.empty() {
		return
	}

	next := l.pending.take(l.plan.roots)

	l.running = true

	l.scans.Go(func() {
		defer func() {
			if cause := recover(); cause != nil {
				l.done <- outcome{err: fmt.Errorf("%w: %v", errPanicked, cause), missing: nil}
			}
		}()

		l.done <- l.w.scan(ctx, &next)
	})
}

// mark records a path that changed in a music folder, which is rescanned once the changes
// settle.
//
// Parameters:
//   - root: the music folder.
//   - path: the path that changed.
func (l *loop) mark(root, path string) {
	l.pending.add(root, path, time.Now(), l.w.debounce, l.w.most)
	l.arm()
}

// pollRoots queues a rescan of every polled folder whole, due at once. A missing folder is
// rescanned only once it holds files again. Then it is watched again if its file system allows.
//
// Parameters:
//   - ctx: stops the walk of a folder watched again.
func (l *loop) pollRoots(ctx context.Context) {
	now := time.Now()

	for _, root := range l.plan.roots {
		if l.polled[root] && (!l.missing[root] || l.found(ctx, root)) {
			l.pending.add(root, root, now, 0, 0)
		}
	}

	l.resetTicker()
	l.report()
	l.arm()
}

// queueFull queues a rescan of every music folder whole, which drops the tracks of folders the
// settings do not list.
//
// Parameters:
//   - wait: how long the rescan waits for more changes.
func (l *loop) queueFull(wait time.Duration) {
	l.pending.addFull(time.Now(), wait, l.w.most)
	l.arm()
}

// step waits for one event of the loop and handles it. The event is one of these:
//   - the end of ctx.
//   - a change of the settings.
//   - a change in a watched folder or a failure of the watch.
//   - the timer of the pending rescan.
//   - the timer of the checks.
//   - the end of a rescan.
//
// Parameters:
//   - ctx: the lifetime of the run.
//
// Returns:
//   - bool: false once ctx ends.
func (l *loop) step(ctx context.Context) bool {
	select {
	case <-ctx.Done():
		return false
	case _, ok := <-l.changes:
		if !ok {
			l.changes = nil

			return true
		}

		l.replan(ctx)
	case event, ok := <-l.events():
		if !ok {
			l.lost()

			return true
		}

		l.event(ctx, event)
	case err := <-l.errs():
		l.watchFailed(err)
	case <-l.timer.C:
		l.fire(ctx)
	case <-l.tick():
		l.pollRoots(ctx)
	case err := <-l.done:
		l.finished(err)
	}

	return true
}

// stop stops the timers and waits for the rescan that runs, which the end of the run's context
// stops. Then it closes the notifier.
func (l *loop) stop() {
	l.timer.Stop()

	if l.ticker != nil {
		l.ticker.Stop()
	}

	l.scans.Wait()

	if l.fs == nil {
		return
	}

	err := l.fs.Close()
	if err != nil {
		l.w.log.Debug().Err(err).Msg("could not close the watch")
	}
}

// tick returns the timer of the checks, or nil while none runs.
//
// Returns:
//   - <-chan [time.Time]: the timer's channel.
func (l *loop) tick() <-chan time.Time {
	if l.ticker == nil {
		return nil
	}

	return l.ticker.C
}
