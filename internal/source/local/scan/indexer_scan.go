// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scan

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// turn lets one scan of the index run at a time. The scans the user asks for are refused while
// one runs, and the ones the running gofi starts itself wait for their turn.
type turn struct {
	// slot holds a value while a scan runs.
	slot chan struct{}
}

// meter tells how far a whole scan of the music folders has come, in percent. It tells once as
// the scan starts and each time its percentage changes. It tells once more as the scan ends.
type meter struct {
	// report hears the percentage, and whether the scan runs.
	report func(percent int, running bool)
	// next receives each step too, such as the progress gofi local scan streams, or is nil.
	next func(found, total int)
	// percent is the percentage last reported.
	percent int
}

// fullPercent is how far a scan that came to every file has come.
const fullPercent = 100

// errScanning is returned for a scan asked for while one runs.
var errScanning = errors.New("a scan of the music folders is running")

// newTurn returns a turn that is free for a scan to take.
//
// Returns:
//   - turn: the turn.
func newTurn() turn {
	return turn{slot: make(chan struct{}, 1)}
}

// done ends the turn of the scan that took it.
func (t turn) done() {
	<-t.slot
}

// take takes the turn unless a scan has taken it.
//
// Returns:
//   - bool: whether the turn was taken.
func (t turn) take() bool {
	select {
	case t.slot <- struct{}{}:
		return true
	default:
		return false
	}
}

// wait takes the turn once the scan that has it ends.
//
// Parameters:
//   - ctx: stops the wait.
//
// Returns:
//   - error: the cancellation of ctx.
func (t turn) wait(ctx context.Context) error {
	select {
	case t.slot <- struct{}{}:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("wait for the scan that runs: %w", ctx.Err())
	}
}

// newMeter returns a meter of a scan that has not started.
//
// Parameters:
//   - report: hears the percentage, and whether the scan runs.
//   - next: receives each step too, or is nil.
//
// Returns:
//   - *meter: the meter.
func newMeter(report func(percent int, running bool), next func(found, total int)) *meter {
	return &meter{report: report, next: next, percent: 0}
}

// begin reports that a scan started.
func (m *meter) begin() {
	m.percent = 0

	m.report(0, true)
}

// end reports that the scan ended, with or without a failure.
func (m *meter) end() {
	m.report(m.percent, false)
}

// step takes in how far the scan has come, and reports when its percentage changed.
//
// Parameters:
//   - found: how many audio files the scan has come to.
//   - total: how many the count found.
func (m *meter) step(found, total int) {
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

	m.report(percent, true)
}

// fullScan indexes the folders whole during the scan's turn, and records them as the folders
// the last whole scan covered.
//
// Parameters:
//   - ctx: stops the count and the scan.
//   - roots: the folders.
//   - progress: tells how far the scan has come, or is nil for a scan that counts nothing
//     first.
//
// Returns:
//   - source.ScanResult: what the scan found.
//   - error: the count or scan failure.
func (ix *Indexer) fullScan(ctx context.Context, roots []string, progress *meter) (source.ScanResult, error) {
	var (
		res source.ScanResult
		err error
	)

	if progress != nil {
		progress.begin()

		res, err = ix.scanner().ScanCounted(ctx, roots, progress.step)

		progress.end()
	} else {
		res, err = ix.scanner().Scan(ctx, roots)
	}

	if err != nil {
		return source.ScanResult{}, fmt.Errorf("scan library: %w", err)
	}

	ix.lastFull = slices.Clone(roots)
	ix.fulls.Add(1)

	return res, nil
}

// scanWhole indexes roots whole once its turn comes, as the startup rescan and a change of the
// music folders do. It skips the scan when a whole scan of the same folders ended while it
// waited, which leaves nothing for it to find. The first run or gofi local scan may have started
// such a scan.
//
// Parameters:
//   - ctx: stops the wait and the scan.
//   - roots: the folders.
//   - progress: tells how far the scan has come.
//
// Returns:
//   - source.ScanResult: what the scan found, or nothing when it was not needed.
//   - error: the cancellation of ctx, or the count or scan failure.
func (ix *Indexer) scanWhole(ctx context.Context, roots []string, progress *meter) (source.ScanResult, error) {
	return ix.scanWholeSince(ctx, roots, progress, ix.fulls.Load())
}

// scanWholeSince indexes roots whole once its turn comes, unless a whole scan of the same folders
// ended after the count of whole scans was ended.
//
// Parameters:
//   - ctx: stops the wait and the scan.
//   - roots: the folders.
//   - progress: tells how far the scan has come.
//   - ended: how many whole scans had ended when the scan was asked for.
//
// Returns:
//   - source.ScanResult: what the scan found, or nothing when it was not needed.
//   - error: the cancellation of ctx, or the count or scan failure.
func (ix *Indexer) scanWholeSince(
	ctx context.Context, roots []string, progress *meter, ended uint64,
) (source.ScanResult, error) {
	err := ix.turn.wait(ctx)
	if err != nil {
		return source.ScanResult{}, err
	}

	defer ix.turn.done()

	if ix.fulls.Load() != ended && slices.Equal(ix.lastFull, roots) {
		return source.ScanResult{}, nil
	}

	return ix.fullScan(ctx, roots, progress)
}

// scanPaths indexes the paths that changed inside a music folder once its turn comes, as a watch
// of the folder requests.
//
// Parameters:
//   - ctx: stops the wait and the scan.
//   - root: the music folder.
//   - paths: the folders and files that changed.
//
// Returns:
//   - source.ScanResult: what the scan found.
//   - error: the cancellation of ctx, or the scan failure.
func (ix *Indexer) scanPaths(ctx context.Context, root string, paths []string) (source.ScanResult, error) {
	err := ix.turn.wait(ctx)
	if err != nil {
		return source.ScanResult{}, err
	}

	defer ix.turn.done()

	res, err := ix.scanner().ScanDirs(ctx, root, paths)
	if err != nil {
		return source.ScanResult{}, fmt.Errorf("scan %s: %w", root, err)
	}

	return res, nil
}

// scanOnce indexes roots unless a scan runs already, so the first run's scan and the one gofi
// local scan asks for never index the same folders at once.
//
// Parameters:
//   - ctx: stops the count and the scan.
//   - roots: the folders.
//   - progress: tells how far the scan has come, or is nil for a scan that counts nothing
//     first.
//
// Returns:
//   - source.ScanResult: what the scan found.
//   - error: an error when a scan is already running, or the count or scan failure.
func (ix *Indexer) scanOnce(ctx context.Context, roots []string, progress *meter) (source.ScanResult, error) {
	if !ix.turn.take() {
		return source.ScanResult{}, errScanning
	}

	defer ix.turn.done()

	return ix.fullScan(ctx, roots, progress)
}
