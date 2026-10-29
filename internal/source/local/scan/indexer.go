// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scan

import (
	"context"
	"fmt"
	"sync/atomic"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Indexer keeps the index of the music folders, as gofi config set local.paths and gofi
// library scan do. It records the music folders and counts their audio files. It scans them one
// scan at a time. The scans the user asks for are refused while one runs, and the rescans a
// watch of the folders asks for wait for their turn.
type Indexer struct {
	// db is the open store, which holds the index.
	db *store.Store
	// cfg is the settings, which hold the music folders.
	cfg *settings.Settings
	// ff is the ffmpeg decoder, which the scans read lengths with, or nil.
	ff *ffmpeg.Decoder
	// log receives what the rescans of a watch found.
	log *zerolog.Logger
	// progress hears how far a whole scan has come.
	progress func(percent int, running bool)
	// scanned hears of the scans the user asked for, and of the rescans that changed the index.
	scanned func(changed bool)
	// turn is the turn of the scan that runs.
	turn turn
	// lastFull is the folders the last whole scan covered. Only the scan that holds the turn
	// reads or writes it.
	lastFull []string
	// fulls counts the whole scans that ended, so a scan that waited for its turn knows whether
	// one covered its folders meanwhile.
	fulls atomic.Uint64
}

// IndexerOptions configures [NewIndexer].
type IndexerOptions struct {
	// DB is the open store, which holds the index.
	DB *store.Store
	// Settings hold the music folders.
	Settings *settings.Settings
	// FFmpeg is the ffmpeg decoder, which the scans read lengths with, or nil.
	FFmpeg *ffmpeg.Decoder
	// Log receives what the rescans of a watch found, or is nil to log nothing.
	Log *zerolog.Logger
	// Progress hears how far a whole scan of [Indexer.ScanLibrary] or [Indexer.ScanAll] has
	// come, in percent. It hears once as the scan starts and each time its percentage changes.
	// It hears once more as the scan ends, with running false. It is nil to hear nothing.
	Progress func(percent int, running bool)
	// Scanned hears of each scan [Indexer.ScanLibrary] ran, and of each rescan of a watch that
	// changed the index. It hears whether the scan added, changed or removed a track. It is nil
	// to hear nothing.
	Scanned func(changed bool)
}

// NewIndexer returns the indexer of the music folders, with no scan running.
//
// Parameters:
//   - opts: the store, the settings, the ffmpeg decoder, the logger and what hears of the scans.
//
// Returns:
//   - *Indexer: the indexer.
func NewIndexer(opts *IndexerOptions) *Indexer {
	log, progress, scanned := opts.Log, opts.Progress, opts.Scanned

	if log == nil {
		nop := zerolog.Nop()

		log = &nop
	}

	if progress == nil {
		progress = func(int, bool) {}
	}

	if scanned == nil {
		scanned = func(bool) {}
	}

	return &Indexer{
		db: opts.DB, cfg: opts.Settings, ff: opts.FFmpeg, log: log, progress: progress, scanned: scanned,
		turn: newTurn(), lastFull: nil, fulls: atomic.Uint64{},
	}
}

// MusicRoots returns the folders a scan of the music folders covers, as gofi local scan
// scans them: the ones the settings hold, or the OS music folder when they hold none.
//
// Parameters:
//   - ctx: bounds the settings read.
//   - cfg: the settings.
//
// Returns:
//   - []string: the folders.
//   - error: [ErrNoFolders], or the settings failure.
func MusicRoots(ctx context.Context, cfg settings.Reader) ([]string, error) {
	folders, err := settings.Get(ctx, cfg, settings.LocalPaths)
	if err != nil {
		return nil, fmt.Errorf("read library folders: %w", err)
	}

	return Roots(folders, dirs.Music())
}

// CountFiles counts the audio files a scan of folders would read, each folder expanded as the
// music folders setting stores it. A folder that is not there counts as missing.
//
// Parameters:
//   - ctx: stops the walk.
//   - folders: the folders, such as ~/Music.
//
// Returns:
//   - source.FileCount: the files and the missing folders.
//   - error: the cancellation of ctx.
func (ix *Indexer) CountFiles(ctx context.Context, folders []string) (source.FileCount, error) {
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

	found, err := ix.scanner().Count(ctx, roots)
	if err != nil {
		return source.FileCount{}, fmt.Errorf("count audio files: %w", err)
	}

	found.Missing = append(missing, found.Missing...)

	return found, nil
}

// Folders reads the music folders, as the settings hold them.
//
// Parameters:
//   - ctx: bounds the read.
//
// Returns:
//   - []string: the folders.
//   - error: the settings failure.
func (ix *Indexer) Folders(ctx context.Context) ([]string, error) {
	folders, err := settings.Get(ctx, ix.cfg, settings.LocalPaths)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", settings.LocalPathsKey, err)
	}

	return folders, nil
}

// KeepFolders records folders as the music folders, as gofi config set local.paths does.
//
// Parameters:
//   - ctx: bounds the write.
//   - folders: the folders, expanded as the setting stores them.
//
// Returns:
//   - error: the settings failure.
func (ix *Indexer) KeepFolders(ctx context.Context, folders []string) error {
	_, err := ix.cfg.Set(ctx, settings.LocalPathsKey, folders)
	if err != nil {
		return fmt.Errorf("set %s: %w", settings.LocalPathsKey, err)
	}

	return nil
}

// Scan indexes the music folders the settings hold, as the first run does once it kept them.
// It is refused while a scan runs already. It counts nothing first, and nothing hears of it.
//
// Parameters:
//   - ctx: stops the scan.
//
// Returns:
//   - source.ScanResult: what the scan found.
//   - error: [ErrScanning], or the settings or scan failure.
func (ix *Indexer) Scan(ctx context.Context) (source.ScanResult, error) {
	roots, err := settings.Get(ctx, ix.cfg, settings.LocalPaths)
	if err != nil {
		return source.ScanResult{}, fmt.Errorf("read %s: %w", settings.LocalPathsKey, err)
	}

	return ix.scanOnce(ctx, roots, nil)
}

// ScanLibrary indexes the folders [MusicRoots] returns, as gofi local scan does. It is refused
// while a scan runs already. It counts the audio files first, so progress and the indexer's own
// Progress can tell how far the scan has come. The indexer's Scanned hears of the scan once it
// went through.
//
// Parameters:
//   - ctx: stops the count and the scan.
//   - progress: receives how many audio files the scan has come to and how many there are, on
//     the goroutine that called ScanLibrary, or is nil.
//
// Returns:
//   - source.ScanResult: what the scan found.
//   - error: [ErrScanning], [ErrNoFolders], or the settings, count or scan failure.
func (ix *Indexer) ScanLibrary(ctx context.Context, progress func(found, total int)) (source.ScanResult, error) {
	roots, err := MusicRoots(ctx, ix.cfg)
	if err != nil {
		return source.ScanResult{}, err
	}

	res, err := ix.scanOnce(ctx, roots, newMeter(ix.progress, progress))
	if err != nil {
		return source.ScanResult{}, err
	}

	ix.scanned(changedIndex(&res))

	return res, nil
}

// scanner returns a scanner of the index that reads what ffmpeg decodes when it is installed.
//
// Returns:
//   - *Scanner: the scanner.
func (ix *Indexer) scanner() *Scanner {
	scanner := NewScanner(ix.db)
	if ix.ff != nil {
		scanner.UseFFmpeg(ix.ff)
	}

	return scanner
}
