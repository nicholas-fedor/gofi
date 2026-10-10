// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"sync/atomic"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/stations"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// LibrarySetup keeps what the first run picks: the music folders, which it counts and scans,
// and the radio stations it adds. Its calls run outside the update loop.
type LibrarySetup interface {
	// CountFiles counts the audio files a scan of folders would read.
	CountFiles(ctx context.Context, folders []string) (library.FileCount, error)
	// KeepFolders records folders as the music folders.
	KeepFolders(ctx context.Context, folders []string) error
	// Scan indexes the music folders.
	Scan(ctx context.Context) (library.Result, error)
	// AddStation adds an internet radio station with the details known of it.
	AddStation(ctx context.Context, name, rawURL string, details stations.Details) error
}

// libraryAdmin sets up the library of the running gofi in-process, as gofi config set,
// gofi library scan and gofi radio add do.
type libraryAdmin struct {
	// db is the open store, which holds the index and the stations.
	db *store.Store
	// cfg is the settings, which hold the music folders.
	cfg *settings.Settings
	// ff is the ffmpeg decoder, which the scan reads lengths with, or nil.
	ff *audio.FFmpeg
	// scanning is the turn of the scan that runs, which refuses a second one the user asks for
	// until it ends, and makes the ones gofi starts itself wait.
	scanning scanTurn
	// lastFull is the folders the last whole scan covered. Only the scan that holds the turn
	// reads or writes it.
	lastFull []string
	// fulls counts the whole scans that ended, so a scan that waited for its turn knows whether
	// one covered its folders meanwhile.
	fulls atomic.Uint64
}

// The admin keeps what the first run picks.
var _ LibrarySetup = (*libraryAdmin)(nil)

// newLibraryAdmin returns the library admin of the running gofi, with no scan running.
//
// Parameters:
//   - db: the open store, which holds the index and the stations.
//   - cfg: the settings, which hold the music folders.
//   - ff: the ffmpeg decoder, which the scans read lengths with, or nil.
//
// Returns:
//   - *libraryAdmin: the admin.
func newLibraryAdmin(db *store.Store, cfg *settings.Settings, ff *audio.FFmpeg) *libraryAdmin {
	return &libraryAdmin{db: db, cfg: cfg, ff: ff, lastFull: nil, scanning: newScanTurn(), fulls: atomic.Uint64{}}
}

// AddStation adds an internet radio station through [stations.AddDetailed].
//
// Parameters:
//   - ctx: bounds the write.
//   - name: the station name.
//   - rawURL: the stream address.
//   - details: what is known of the station, such as the genre and the country the user gave.
//
// Returns:
//   - error: a stations error such as [stations.ErrExists] or [stations.ErrBadURL], or the
//     write failure.
func (a *libraryAdmin) AddStation(ctx context.Context, name, rawURL string, details stations.Details) error {
	_, err := stations.AddDetailed(ctx, a.db, name, rawURL, details)

	return err //nolint:wrapcheck // stations errors already say what failed.
}

// CountFiles counts the audio files a scan of folders would read, each folder expanded as the
// music folders setting stores it. A folder that is not there counts as missing.
//
// Parameters:
//   - ctx: stops the walk.
//   - folders: the folders, such as ~/Music.
//
// Returns:
//   - library.FileCount: the files and the missing folders.
//   - error: the cancellation of ctx.
func (a *libraryAdmin) CountFiles(ctx context.Context, folders []string) (library.FileCount, error) {
	roots := make([]string, 0, len(folders))
	missing := make([]string, 0, len(folders))

	for _, folder := range folders {
		root, err := settings.ExpandPath(folder)
		if err != nil {
			missing = append(missing, folder)

			continue
		}

		roots = append(roots, root)
	}

	found, err := a.scanner().Count(ctx, roots)
	if err != nil {
		return library.FileCount{}, fmt.Errorf("count audio files: %w", err)
	}

	found.Missing = append(missing, found.Missing...)

	return found, nil
}

// KeepFolders records folders as the music folders, as gofi config set library.paths does.
//
// Parameters:
//   - ctx: bounds the write.
//   - folders: the folders, expanded as the setting stores them.
//
// Returns:
//   - error: the settings failure.
func (a *libraryAdmin) KeepFolders(ctx context.Context, folders []string) error {
	_, err := a.cfg.Set(ctx, libraryPathsKey, folders)
	if err != nil {
		return fmt.Errorf("set %s: %w", libraryPathsKey, err)
	}

	return nil
}

// Scan indexes the music folders, as gofi library scan does, unless a scan runs already.
//
// Parameters:
//   - ctx: stops the scan.
//
// Returns:
//   - library.Result: what the scan found.
//   - error: errScanning, or the settings or scan failure.
func (a *libraryAdmin) Scan(ctx context.Context) (library.Result, error) {
	roots, err := a.cfg.Paths(ctx, libraryPathsKey)
	if err != nil {
		return library.Result{}, fmt.Errorf("read %s: %w", libraryPathsKey, err)
	}

	return a.scanOnce(ctx, roots, nil)
}

// scanner returns a scanner of the index that reads what ffmpeg decodes when it is installed.
//
// Returns:
//   - *library.Scanner: the scanner.
func (a *libraryAdmin) scanner() *library.Scanner {
	scanner := library.NewScanner(a.db)
	if a.ff != nil {
		scanner.UseFFmpeg(a.ff)
	}

	return scanner
}
