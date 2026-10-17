// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/sources/local/watch"
)

// scanProgressMsg tells the model how far a whole scan of the music folders has come, which the
// Local card shows in place of its status while the scan runs.
type scanProgressMsg struct {
	// percent is how far the scan has come, from 0 to 100.
	percent int
	// running reports whether the scan runs. The last message of a scan says it ended.
	running bool
}

// libraryWatchMsg tells the model how the running gofi keeps the music folders current, which
// the Local card's details show.
type libraryWatchMsg struct {
	// status is how the folders are kept current.
	status watch.Status
}

// scanMeter tells the TUI how far a whole scan of the music folders has come: once as the scan
// starts, each time its percentage changes, and once as it ends.
type scanMeter struct {
	// send hands a message to the TUI, such as [tea.Program.Send].
	send func(tea.Msg)
	// next receives each step too, such as the progress gofi library scan streams, or is nil.
	next func(found, total int)
	// percent is the percentage last sent.
	percent int
}

// libraryUpkeep rescans the music folders for the watch of them, through the turn the library
// admin scans by, and tells the TUI of each rescan that changed the index.
type libraryUpkeep struct {
	// admin scans the index.
	admin *libraryAdmin
	// send hands a message to the TUI, such as [tea.Program.Send].
	send func(tea.Msg)
	// log receives what the rescans found.
	log *zerolog.Logger
}

// fullPercent is how far a scan that came to every file has come.
const fullPercent = 100

// The upkeep rescans the folders the watch asks for.
var _ watch.Indexer = (*libraryUpkeep)(nil)

// newScanMeter returns a meter of a scan that has not started.
//
// Parameters:
//   - send: hands a message to the TUI.
//   - next: receives each step too, or is nil.
//
// Returns:
//   - *scanMeter: the meter.
func newScanMeter(send func(tea.Msg), next func(found, total int)) *scanMeter {
	return &scanMeter{send: send, next: next, percent: 0}
}

// begin tells the TUI a scan started.
func (m *scanMeter) begin() {
	m.percent = 0

	m.send(scanProgressMsg{percent: 0, running: true})
}

// end tells the TUI the scan ended, whether or not it failed.
func (m *scanMeter) end() {
	m.send(scanProgressMsg{percent: m.percent, running: false})
}

// step takes in how far the scan has come, and tells the TUI when its percentage changed.
//
// Parameters:
//   - found: how many audio files the scan has come to.
//   - total: how many the count found.
func (m *scanMeter) step(found, total int) {
	if m.next != nil {
		m.next(found, total)
	}

	percent := fullPercent
	if total > 0 {
		percent = min(found*fullPercent/total, fullPercent)
	}

	if percent == m.percent {
		return
	}

	m.percent = percent

	m.send(scanProgressMsg{percent: percent, running: true})
}

// ScanAll indexes roots whole once no other scan runs, and tells the TUI how far it has come.
// The log gets the counts, the failed files among them, and each failure at warn, so a run at
// the default level shows why files were left out.
//
// Parameters:
//   - ctx: stops the wait and the scan.
//   - roots: the music folders.
//
// Returns:
//   - []string: the music folders the scan found missing, whose tracks it kept.
//   - error: the cancellation of ctx, or the count or scan failure.
func (u *libraryUpkeep) ScanAll(ctx context.Context, roots []string) ([]string, error) {
	res, err := u.admin.scanAll(ctx, roots, newScanMeter(u.send, nil))
	if err != nil {
		return nil, err
	}

	u.log.Info().Int("added", res.Added).Int("updated", res.Updated).Int("removed", res.Removed).
		Int("failed", res.Failed).Strs("missing", res.Missing).Msg("rescanned the music folders")
	u.logFailures(&res, zerolog.WarnLevel)
	u.landed(&res)

	return res.Missing, nil
}

// ScanDirs indexes the paths that changed inside the music folder root once no other scan
// runs. The log gets the counts, the failed files among them, and each failure, all at debug.
//
// Parameters:
//   - ctx: stops the wait and the scan.
//   - root: the music folder.
//   - paths: the folders and files that changed.
//
// Returns:
//   - []string: the music folder when the scan found it missing, whose tracks it kept.
//   - error: the cancellation of ctx, or the scan failure.
func (u *libraryUpkeep) ScanDirs(ctx context.Context, root string, paths []string) ([]string, error) {
	res, err := u.admin.scanDirs(ctx, root, paths)
	if err != nil {
		return nil, err
	}

	u.log.Debug().Str("folder", root).Int("added", res.Added).Int("updated", res.Updated).
		Int("removed", res.Removed).Int("failed", res.Failed).Msg("rescanned the paths that changed")
	u.logFailures(&res, zerolog.DebugLevel)
	u.landed(&res)

	return res.Missing, nil
}

// landed tells the TUI that a rescan changed the index, so it lists the local files again.
//
// Parameters:
//   - res: what the rescan found.
func (u *libraryUpkeep) landed(res *local.Result) {
	if changedIndex(res) {
		u.send(libraryScannedMsg{err: nil, changed: true})
	}
}

// logFailures logs each file a rescan could not read, as gofi library scan prints them, and how
// many more failed past the errors the result keeps.
//
// Parameters:
//   - res: what the rescan found.
//   - level: the level the failures are logged at.
func (u *libraryUpkeep) logFailures(res *local.Result, level zerolog.Level) {
	for _, err := range res.Errors {
		u.log.WithLevel(level).Err(err).Msg("could not index a file")
	}

	if more := res.Failed - len(res.Errors); more > 0 {
		u.log.WithLevel(level).Int("more", more).Msg("more files could not be indexed")
	}
}

// report hands the watch's status to the TUI.
//
// Parameters:
//   - status: how the folders are kept current.
func (u *libraryUpkeep) report(status watch.Status) {
	u.send(libraryWatchMsg{status: status})
}

// changedIndex reports whether a scan added, changed or removed a track, which the listings
// show. A file whose header or loudness tags alone were read changes no listing.
//
// Parameters:
//   - res: what the scan found.
//
// Returns:
//   - bool: whether the index's tracks changed.
func changedIndex(res *local.Result) bool {
	return res.Added+res.Updated+res.Removed > 0
}

// keepLibrary keeps the index of the music folders current until ctx ends: it rescans them once
// the TUI is up, watches them, and follows the library settings. The rescans go through the
// library admin's turn, so they never run at once with a scan the first run or gofi library
// scan starts.
//
// Parameters:
//   - ctx: the lifetime of the watch.
//   - cfg: the settings, which hold the music folders and how to watch them.
//   - admin: scans the index.
//   - send: hands a message to the TUI, such as [tea.Program.Send], which waits until the TUI
//     runs.
//   - log: the logger for the rescans.
func keepLibrary(
	ctx context.Context, cfg *settings.Settings, admin *libraryAdmin, send func(tea.Msg), log *zerolog.Logger,
) {
	upkeep := &libraryUpkeep{admin: admin, send: send, log: log}
	watcher := watch.New(&watch.Options{Indexer: upkeep, Settings: cfg, Log: log, Report: upkeep.report})

	// The watch follows the settings from before it reads them, so it misses no change.
	watcher.Run(ctx, cfg.Changes(ctx))
}
