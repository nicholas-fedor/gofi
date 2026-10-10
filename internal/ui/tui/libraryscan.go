// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/library"
)

// errScanning is returned for a scan asked for while one runs.
var errScanning = errors.New("a scan of the music folders is running")

// scanFolders indexes the music folders the settings hold, or the OS music folder when they hold
// none, as gofi library scan does without a running gofi, unless a scan runs already. It counts
// the audio files first, so progress can tell how far the scan has come.
//
// Parameters:
//   - ctx: stops the count and the scan.
//   - progress: receives how many audio files the scan has come to, and how many there are, on
//     the goroutine that called scanFolders.
//
// Returns:
//   - library.Result: what the scan found.
//   - error: errScanning, [library.ErrNoFolders], or the settings, count or scan failure.
func (a *libraryAdmin) scanFolders(ctx context.Context, progress func(found, total int)) (library.Result, error) {
	folders, err := a.cfg.Paths(ctx, libraryPathsKey)
	if err != nil {
		return library.Result{}, fmt.Errorf("read %s: %w", libraryPathsKey, err)
	}

	roots, err := library.Roots(folders, dirs.Music())
	if err != nil {
		return library.Result{}, err //nolint:wrapcheck // The error says what to set.
	}

	return a.scanOnce(ctx, roots, progress)
}

// scanOnce indexes roots unless a scan runs already, so the first run's scan and the one gofi
// library scan asks for never index the same folders at once.
//
// Parameters:
//   - ctx: stops the count and the scan.
//   - roots: the folders.
//   - progress: receives how many audio files the scan has come to, and how many there are, or
//     is nil for a scan that counts nothing first.
//
// Returns:
//   - library.Result: what the scan found.
//   - error: errScanning, or the count or scan failure.
func (a *libraryAdmin) scanOnce(
	ctx context.Context, roots []string, progress func(found, total int),
) (library.Result, error) {
	if !a.scanning.CompareAndSwap(false, true) {
		return library.Result{}, errScanning
	}

	defer a.scanning.Store(false)

	var (
		res library.Result
		err error
	)

	if progress != nil {
		res, err = a.scanner().ScanCounted(ctx, roots, progress)
	} else {
		res, err = a.scanner().Scan(ctx, roots)
	}

	if err != nil {
		return library.Result{}, fmt.Errorf("scan library: %w", err)
	}

	return res, nil
}
