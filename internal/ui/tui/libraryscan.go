// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/library"
)

// scanTurn lets one scan of the index run at a time. The scans the user asks for are refused
// while one runs, and the ones the running gofi starts itself wait for their turn.
type scanTurn struct {
	// slot holds a value while a scan runs.
	slot chan struct{}
}

// errScanning is returned for a scan asked for while one runs.
var errScanning = errors.New("a scan of the music folders is running")

// newScanTurn returns a turn no scan holds.
//
// Returns:
//   - scanTurn: the turn.
func newScanTurn() scanTurn {
	return scanTurn{slot: make(chan struct{}, 1)}
}

// done ends the turn of the scan that holds it.
func (t scanTurn) done() {
	<-t.slot
}

// take takes the turn unless a scan holds it.
//
// Returns:
//   - bool: whether the turn was taken.
func (t scanTurn) take() bool {
	select {
	case t.slot <- struct{}{}:
		return true
	default:
		return false
	}
}

// wait takes the turn once the scan that holds it ends.
//
// Parameters:
//   - ctx: stops the wait.
//
// Returns:
//   - error: the cancellation of ctx.
func (t scanTurn) wait(ctx context.Context) error {
	select {
	case t.slot <- struct{}{}:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("wait for the scan that runs: %w", ctx.Err())
	}
}

// fullScan indexes roots whole while the scan holds the turn, and records them as the folders
// the last whole scan covered.
//
// Parameters:
//   - ctx: stops the count and the scan.
//   - roots: the folders.
//   - meter: tells the TUI how far the scan has come, or is nil for a scan that counts nothing
//     first.
//
// Returns:
//   - library.Result: what the scan found.
//   - error: the count or scan failure.
func (a *libraryAdmin) fullScan(ctx context.Context, roots []string, meter *scanMeter) (library.Result, error) {
	var (
		res library.Result
		err error
	)

	if meter != nil {
		meter.begin()

		res, err = a.scanner().ScanCounted(ctx, roots, meter.step)

		meter.end()
	} else {
		res, err = a.scanner().Scan(ctx, roots)
	}

	if err != nil {
		return library.Result{}, fmt.Errorf("scan library: %w", err)
	}

	a.lastFull = slices.Clone(roots)
	a.fulls.Add(1)

	return res, nil
}

// scanAll indexes roots whole once its turn comes, as the startup rescan and a change of the
// music folders do, unless a whole scan of the same folders ended while it waited, such as the
// one the first run or gofi library scan started, which leaves nothing for it to find.
//
// Parameters:
//   - ctx: stops the wait and the scan.
//   - roots: the folders.
//   - meter: tells the TUI how far the scan has come.
//
// Returns:
//   - library.Result: what the scan found, or nothing when it was not needed.
//   - error: the cancellation of ctx, or the count or scan failure.
func (a *libraryAdmin) scanAll(ctx context.Context, roots []string, meter *scanMeter) (library.Result, error) {
	return a.scanAllSince(ctx, roots, meter, a.fulls.Load())
}

// scanAllSince indexes roots whole once its turn comes, unless a whole scan of the same folders
// ended after the count of whole scans was ended.
//
// Parameters:
//   - ctx: stops the wait and the scan.
//   - roots: the folders.
//   - meter: tells the TUI how far the scan has come.
//   - ended: how many whole scans had ended when the scan was asked for.
//
// Returns:
//   - library.Result: what the scan found, or nothing when it was not needed.
//   - error: the cancellation of ctx, or the count or scan failure.
func (a *libraryAdmin) scanAllSince(
	ctx context.Context, roots []string, meter *scanMeter, ended uint64,
) (library.Result, error) {
	err := a.scanning.wait(ctx)
	if err != nil {
		return library.Result{}, err
	}

	defer a.scanning.done()

	if a.fulls.Load() != ended && slices.Equal(a.lastFull, roots) {
		return library.Result{}, nil
	}

	return a.fullScan(ctx, roots, meter)
}

// scanDirs indexes paths inside the music folder root once its turn comes, as a watch of the
// folder asks when they changed.
//
// Parameters:
//   - ctx: stops the wait and the scan.
//   - root: the music folder.
//   - paths: the folders and files that changed.
//
// Returns:
//   - library.Result: what the scan found.
//   - error: the cancellation of ctx, or the scan failure.
func (a *libraryAdmin) scanDirs(ctx context.Context, root string, paths []string) (library.Result, error) {
	err := a.scanning.wait(ctx)
	if err != nil {
		return library.Result{}, err
	}

	defer a.scanning.done()

	res, err := a.scanner().ScanDirs(ctx, root, paths)
	if err != nil {
		return library.Result{}, fmt.Errorf("scan %s: %w", root, err)
	}

	return res, nil
}

// scanFolders indexes the music folders the settings hold, or the OS music folder when they hold
// none, as gofi library scan does without a running gofi, unless a scan runs already. It counts
// the audio files first, so progress can tell how far the scan has come.
//
// Parameters:
//   - ctx: stops the count and the scan.
//   - meter: tells the TUI how far the scan has come, and hands each step on, on the goroutine
//     that called scanFolders.
//
// Returns:
//   - library.Result: what the scan found.
//   - error: errScanning, [library.ErrNoFolders], or the settings, count or scan failure.
func (a *libraryAdmin) scanFolders(ctx context.Context, meter *scanMeter) (library.Result, error) {
	folders, err := a.cfg.Paths(ctx, libraryPathsKey)
	if err != nil {
		return library.Result{}, fmt.Errorf("read %s: %w", libraryPathsKey, err)
	}

	roots, err := library.Roots(folders, dirs.Music())
	if err != nil {
		return library.Result{}, err //nolint:wrapcheck // The error says what to set.
	}

	return a.scanOnce(ctx, roots, meter)
}

// scanOnce indexes roots unless a scan runs already, so the first run's scan and the one gofi
// library scan asks for never index the same folders at once.
//
// Parameters:
//   - ctx: stops the count and the scan.
//   - roots: the folders.
//   - meter: tells the TUI how far the scan has come, or is nil for a scan that counts nothing
//     first.
//
// Returns:
//   - library.Result: what the scan found.
//   - error: errScanning, or the count or scan failure.
func (a *libraryAdmin) scanOnce(ctx context.Context, roots []string, meter *scanMeter) (library.Result, error) {
	if !a.scanning.take() {
		return library.Result{}, errScanning
	}

	defer a.scanning.done()

	return a.fullScan(ctx, roots, meter)
}
