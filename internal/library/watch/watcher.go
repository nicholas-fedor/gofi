// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package watch

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/rs/zerolog"
)

// Indexer rescans the music folders, as the running gofi's library admin does. Its calls wait
// for any scan that runs already, so the index is only ever scanned once at a time. Each returns
// the music folders the scan found missing, as [library.Result.Missing] lists them: folders that
// could not be opened, and folders that hold nothing while the index holds tracks under them.
type Indexer interface {
	// ScanAll indexes roots whole, and drops the tracks of folders that are not in roots.
	ScanAll(ctx context.Context, roots []string) ([]string, error)
	// ScanDirs indexes the folders and files paths names inside the music folder root.
	ScanDirs(ctx context.Context, root string, paths []string) ([]string, error)
}

// Settings reads the library settings, as [settings.Settings] does.
type Settings interface {
	// Bool returns the value of a boolean setting.
	Bool(ctx context.Context, key string) (bool, error)
	// Int returns the value of an integer setting.
	Int(ctx context.Context, key string) (int, error)
	// Paths returns the value of a path list setting.
	Paths(ctx context.Context, key string) ([]string, error)
}

// Status is how the running gofi keeps the music folders current, as the Local card and the
// Settings view's Library section show it.
type Status struct {
	// Folders holds how each music folder is kept current, in the order the settings list them,
	// or is nil while watching is off or there is no music folder.
	Folders []Folder
	// PollEvery is the time between checks of the folders gofi cannot watch, or 0 while it
	// watches every folder, or none.
	PollEvery time.Duration
	// Watching reports whether gofi watches every music folder for changes.
	Watching bool
	// Missing reports whether a music folder is missing, such as a share that is not mounted.
	// Its tracks are kept, and it is checked on a timer until it holds files again.
	Missing bool
}

// Options configures [New].
type Options struct {
	// Indexer rescans the folders.
	Indexer Indexer
	// Settings holds the music folders, whether to watch them and how often to check the
	// folders gofi cannot watch.
	Settings Settings
	// Log receives the failures, which the watcher logs once each.
	Log *zerolog.Logger
	// Report receives the status each time it changes, on the watcher's goroutine, which waits
	// for it.
	Report func(Status)
}

// Watcher keeps the index of the music folders current while gofi runs.
type Watcher struct {
	// indexer rescans the folders.
	indexer Indexer
	// settings holds the library settings.
	settings Settings
	// log receives the failures.
	log *zerolog.Logger
	// report receives the status each time it changes.
	report func(Status)
	// network reports whether a folder lies on a file system whose changes raise no events,
	// such as [onNetwork].
	network func(path string) (bool, error)
	// open opens the notifier the folders are watched through.
	open func() (notifier, error)
	// debounce is how long the watcher waits after the last change before it rescans.
	debounce time.Duration
	// most is the longest the watcher waits after the first change of a burst.
	most time.Duration
}

// Timing of the rescans.
const (
	// Debounce is how long the watcher waits after a change before it rescans, so a burst of
	// changes, such as an album being copied in, is scanned once.
	Debounce = 2 * time.Second
	// maxDelay is the longest a rescan waits for a burst to end, so a long copy still shows
	// its albums as they arrive.
	maxDelay = 30 * time.Second
)

// Log keys.
const (
	// keyFolder names the music folder a log line is about.
	keyFolder = "folder"
)

// errPanicked reports a rescan that panicked, which the watcher recovers from.
var errPanicked = errors.New("rescan panicked")

// New returns a watcher that rescans through opts.Indexer and follows opts.Settings. It does
// nothing until [Watcher.Run].
//
// Parameters:
//   - opts: the indexer, the settings, the logger and the status report.
//
// Returns:
//   - *Watcher: the watcher.
func New(opts *Options) *Watcher {
	return &Watcher{
		indexer: opts.Indexer, settings: opts.Settings, log: opts.Log, report: opts.Report, network: onNetwork,
		open: func() (notifier, error) {
			opened, err := openFS()
			if err != nil {
				return nil, err
			}

			return opened, nil
		},
		debounce: Debounce, most: maxDelay,
	}
}

// Run rescans the music folders once, then keeps the index current until ctx ends: it watches
// each folder and rescans the paths that changed once their changes settle, checks the folders
// it cannot watch on a timer, and follows the library settings through changes. A change of the
// music folders rescans them whole. With library.watch off, the folders are rescanned only at
// startup and when they change. Run returns once every rescan it started has ended, and
// recovers from a panic, which it logs.
//
// Parameters:
//   - ctx: the lifetime of the watcher.
//   - changes: receives a value after each change of the settings, such as
//     [settings.Settings.Changes] gives it, taken before Run reads them so that no change goes
//     unseen. It may close once ctx ends.
func (w *Watcher) Run(ctx context.Context, changes <-chan struct{}) {
	defer func() { w.recovered(recover()) }()

	run := newLoop(w, changes)
	defer run.stop()

	if run.apply(ctx, w.read(ctx, run.plan)) {
		run.queueFull(0)
	}

	run.report()

	for run.step(ctx) {
		// Each step handles one event of the loop.
	}
}

// read reads the library settings, keeping what they held before when they cannot be read.
//
// Parameters:
//   - ctx: bounds the reads.
//   - kept: the plan to keep on a failure.
//
// Returns:
//   - plan: the settings, or kept.
func (w *Watcher) read(ctx context.Context, kept plan) plan {
	next, err := readPlan(ctx, w.settings)
	if err != nil {
		w.log.Warn().Err(err).Msg("could not read the library settings")

		return kept
	}

	return next
}

// recovered logs a panic of the watcher, which stops it while the rest of gofi runs on.
//
// Parameters:
//   - cause: what recover returned, nil when nothing panicked.
func (w *Watcher) recovered(cause any) {
	if cause == nil {
		return
	}

	w.log.Error().Err(fmt.Errorf("%w: %v", errPanicked, cause)).Msg("the music folders are no longer watched")
}

// scan runs one rescan: of every folder whole, or of the paths that changed, folder by folder.
// A full rescan of no folder scans nothing, since it would drop every track.
//
// Parameters:
//   - ctx: stops the rescan.
//   - next: what to rescan.
//
// Returns:
//   - outcome: the music folders the scans found missing, and their failures, joined.
func (w *Watcher) scan(ctx context.Context, next *job) outcome {
	switch {
	case next.full && len(next.roots) == 0:
		return outcome{err: nil, missing: nil}
	case next.full:
		missing, err := w.indexer.ScanAll(ctx, next.roots)

		return outcome{err: err, missing: missing}
	default:
		// The paths that changed are rescanned below.
	}

	var (
		errs    []error
		missing []string
	)

	for _, root := range slices.Sorted(maps.Keys(next.paths)) {
		gone, err := w.indexer.ScanDirs(ctx, root, next.paths[root])
		if err != nil {
			errs = append(errs, err)
		}

		missing = append(missing, gone...)
	}

	return outcome{err: errors.Join(errs...), missing: missing}
}
