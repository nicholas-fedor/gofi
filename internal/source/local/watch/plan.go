// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package watch

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// plan is what the library settings ask of the watcher.
type plan struct {
	// roots are the music folders, as the indexer names them.
	roots []string
	// poll is the time between checks of a folder gofi cannot watch.
	poll time.Duration
	// watch reports whether the folders are watched, the local.watch setting.
	watch bool
}

// readPlan reads the library settings, and the music folders as the indexer names them.
//
// Parameters:
//   - ctx: bounds the reads.
//   - cfg: the settings.
//   - indexer: names the music folders.
//
// Returns:
//   - plan: the music folders, whether to watch them and how often to check the folders gofi
//     cannot watch, at least once a minute.
//   - error: the first failed read.
func readPlan(ctx context.Context, cfg settings.Reader, indexer Indexer) (plan, error) {
	roots, err := indexer.MusicRoots(ctx)
	if err != nil {
		return plan{}, fmt.Errorf("music folders: %w", err)
	}

	watch, err := settings.Get(ctx, cfg, settings.LocalWatch)
	if err != nil {
		return plan{}, fmt.Errorf("read %s: %w", settings.LocalWatch.Name(), err)
	}

	minutes, err := settings.Get(ctx, cfg, settings.LocalPoll)
	if err != nil {
		return plan{}, fmt.Errorf("read %s: %w", settings.LocalPoll.Name(), err)
	}

	return plan{roots: slices.Clone(roots), poll: time.Duration(max(minutes, 1)) * time.Minute, watch: watch}, nil
}

// apply takes in what the settings ask. A change of the music folders, or of whether they are
// watched, watches them again from scratch. A change of the checks' interval restarts the
// timer. Other changes of the settings, such as the theme, change nothing.
//
// Parameters:
//   - ctx: stops the walks that watch the folders.
//   - next: the settings.
//
// Returns:
//   - bool: whether the folders are rescanned whole. They are when the music folders change,
//     which startup counts as. They are also when watching turns on, since no change was seen
//     while it was off. A change that empties the list of music folders starts no rescan,
//     which leaves the index's tracks in place.
func (l *loop) apply(ctx context.Context, next plan) bool {
	foldersChanged := !slices.Equal(l.plan.roots, next.roots)
	watchOn := next.watch && !l.plan.watch
	rewatch := foldersChanged || next.watch != l.plan.watch

	l.plan = next

	if rewatch {
		l.unwatchAll()

		if next.watch {
			l.watchAll(ctx)
		}

		l.pending.keep(next.roots)
	}

	l.resetTicker()

	return len(next.roots) > 0 && (foldersChanged || watchOn)
}

// replan reads the settings after a change and takes them in. When the change requires it, the
// folders are rescanned whole once the change settles.
//
// Parameters:
//   - ctx: bounds the reads and the walks that watch the folders.
func (l *loop) replan(ctx context.Context) {
	if l.apply(ctx, l.w.read(ctx, l.plan)) {
		l.queueFull(l.w.debounce)
	}

	l.report()
}

// folders returns how each music folder is kept current, in the order the settings list them:
// missing, checked on a timer, or watched.
//
// Returns:
//   - []source.WatchedFolder: the folders.
func (l *loop) folders() []source.WatchedFolder {
	folders := make([]source.WatchedFolder, 0, len(l.plan.roots))

	for _, root := range l.plan.roots {
		state := source.FolderWatched

		switch {
		case l.missing[root]:
			state = source.FolderMissing
		case l.polled[root]:
			state = source.FolderPolled
		default:
			// A folder neither missing nor checked on a timer is watched.
		}

		folders = append(folders, source.WatchedFolder{Root: root, State: state})
	}

	return folders
}

// status returns how the folders are kept current. It shows nothing while watching is off or
// there is no folder. It says the folders are checked on a timer while any is, along with any
// folder that is missing. Otherwise every folder is watched. Each folder's own state comes with
// it.
//
// Returns:
//   - source.WatchStatus: the status.
func (l *loop) status() source.WatchStatus {
	switch {
	case !l.plan.watch || len(l.plan.roots) == 0:
		return source.WatchStatus{Folders: nil, PollEvery: 0, Watching: false, Missing: false}
	case len(l.polled) > 0:
		return source.WatchStatus{
			Folders: l.folders(), PollEvery: l.plan.poll, Watching: false, Missing: len(l.missing) > 0,
		}
	default:
		return source.WatchStatus{Folders: l.folders(), PollEvery: 0, Watching: true, Missing: false}
	}
}

// report hands the status to the watcher's report when it changed, and the first time in any
// case.
func (l *loop) report() {
	status := l.status()
	if l.announced && sameStatus(status, l.reported) {
		return
	}

	l.announced, l.reported = true, status

	l.w.report(status)
}

// resetTicker runs the timer of the checks, at the interval the settings give, while a folder
// is checked rather than watched. It stops the timer otherwise. A timer already running at that
// interval keeps its pace, so other changes of the settings do not put the next check off.
func (l *loop) resetTicker() {
	polling := l.plan.watch && len(l.polled) > 0

	switch {
	case !polling && l.ticker != nil:
		l.ticker.Stop()

		l.ticker, l.tickEvery = nil, 0
	case polling && l.ticker == nil:
		l.ticker, l.tickEvery = time.NewTicker(l.plan.poll), l.plan.poll
	case polling && l.tickEvery != l.plan.poll:
		l.ticker.Reset(l.plan.poll)

		l.tickEvery = l.plan.poll
	default:
		// The timer runs as the settings ask already.
	}
}

// sameStatus reports whether two statuses say the same of every music folder.
//
// Parameters:
//   - a: one status.
//   - b: the other.
//
// Returns:
//   - bool: whether they are the same.
func sameStatus(a, b source.WatchStatus) bool {
	return a.PollEvery == b.PollEvery && a.Watching == b.Watching && a.Missing == b.Missing &&
		slices.Equal(a.Folders, b.Folders)
}
