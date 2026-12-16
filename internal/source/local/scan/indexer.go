// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scan

import (
	"context"
	"fmt"
	"os"
	"sync"
	"sync/atomic"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/refusal"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local/scan/scanner"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Indexer keeps the index of the music folders, as "gofi config set local.paths" and
// "gofi local scan" do. It records the music folders and counts their audio files. It scans them
// one scan at a time. The scans the user asks for are refused while one runs, and the rescans
// that a watch of the folders requests wait for their turn.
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
	// articles returns the articles names sort without, or is nil for the default list.
	articles func() catalog.Articles
	// turn is the turn of the scan that runs.
	turn turn
	// music is the OS music folder, or "" when the OS names none. It is the music folder while
	// the settings hold none.
	music string
	// known is what the last whole rescan of a watch could not read, which the next one logs at
	// debug.
	known scanFailures
	// lastFull is the folders the last whole scan covered. Only the scan whose turn it is reads
	// or writes it.
	lastFull []string
	// fulls counts the whole scans that ended, so a scan that waited for its turn knows whether
	// one covered its folders meanwhile.
	fulls atomic.Uint64
	// mu guards known.
	mu sync.Mutex
}

// scanFailures is what a rescan could not read.
type scanFailures struct {
	// files holds the failures the rescan's result kept, by their text.
	files map[string]struct{}
	// more is how many failures the result did not keep.
	more int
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
	// Articles returns the articles names sort without, or is nil for the default list.
	Articles func() catalog.Articles
}

// errNoAudio is returned by [Indexer.Expand] for paths that name no audio file.
var errNoAudio = refusal.New("no audio files")

// errNoFolders is returned by [Indexer.ScanLibrary] when there is no music folder: the settings
// hold none and the OS music folder is not there. It is the caller's mistake.
var errNoFolders = refusal.New("no music folders, set local.paths with gofi config set")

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
		db: opts.DB, cfg: opts.Settings, music: dirs.Music(), ff: opts.FFmpeg, log: log, progress: progress,
		scanned: scanned, articles: opts.Articles, turn: newTurn(), lastFull: nil, fulls: atomic.Uint64{},
		known: scanFailures{files: nil, more: 0}, mu: sync.Mutex{},
	}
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

// Expand turns the files and folders a command names into the files to queue, in the order
// named. A file stays as it is, even one a scan would not read. A folder stands for the audio
// files a scan of it would read, in name order, with ffmpeg's formats only while ffmpeg is
// installed.
//
// Parameters:
//   - ctx: stops the walks.
//   - paths: the absolute paths of files and folders.
//
// Returns:
//   - []string: the files.
//   - error: a refusal when the result would be empty, or the failure to find a path or read a
//     folder.
func (ix *Indexer) Expand(ctx context.Context, paths []string) ([]string, error) {
	walk := ix.scanner()

	var files []string

	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return nil, fmt.Errorf("find %s: %w", path, err)
		}

		if !info.IsDir() {
			files = append(files, path)

			continue
		}

		found, err := walk.Files(ctx, path)
		if err != nil {
			return nil, err //nolint:wrapcheck // Files names the folder it failed to read.
		}

		files = append(files, found...)
	}

	if len(files) == 0 {
		return nil, errNoAudio
	}

	return files, nil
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

// KeepFolders records the music folders, as "gofi config set local.paths" does.
//
// Parameters:
//   - ctx: bounds the write.
//   - folders: the folders, expanded as the setting stores them.
//
// Returns:
//   - error: the settings failure.
func (ix *Indexer) KeepFolders(ctx context.Context, folders []string) error {
	err := settings.Put(ctx, ix.cfg, settings.LocalPaths, folders)
	if err != nil {
		return fmt.Errorf("set %s: %w", settings.LocalPathsKey, err)
	}

	return nil
}

// MusicRoots returns the music folders. Those are the folders of the settings, or the OS music
// folder when the settings have none and that folder exists. The scans of the library and the
// watch of the folders cover these.
//
// Parameters:
//   - ctx: bounds the settings read.
//
// Returns:
//   - []string: the folders, none when the settings hold none and the OS music folder is not
//     there.
//   - error: the settings failure.
func (ix *Indexer) MusicRoots(ctx context.Context) ([]string, error) {
	folders, err := settings.Get(ctx, ix.cfg, settings.LocalPaths)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", settings.LocalPathsKey, err)
	}

	return rootsOrMusic(folders, ix.music), nil
}

// Scan indexes the folders [Indexer.MusicRoots] returns, as the first run does once it kept
// them. It is refused while a scan runs already. It counts nothing first, and nothing hears of
// it.
//
// Parameters:
//   - ctx: stops the scan.
//
// Returns:
//   - source.ScanResult: what the scan found.
//   - error: an error when a scan is already running, or the settings or scan failure.
func (ix *Indexer) Scan(ctx context.Context) (source.ScanResult, error) {
	roots, err := ix.MusicRoots(ctx)
	if err != nil {
		return source.ScanResult{}, err
	}

	return ix.scanOnce(ctx, roots, nil)
}

// ScanLibrary indexes the folders [Indexer.MusicRoots] returns, as gofi local scan does. It is
// refused when there are none, and while a scan runs already. It counts the audio files first,
// so progress and the indexer's own Progress can tell how far the scan has come. The indexer's
// Scanned hears of the scan once it went through.
//
// Parameters:
//   - ctx: stops the count and the scan.
//   - progress: receives how many audio files the scan has come to and how many there are, on
//     the goroutine that called ScanLibrary, or is nil.
//
// Returns:
//   - source.ScanResult: what the scan found.
//   - error: a refusal while a scan runs, a refusal for no music folder, or the settings, count or
//     scan failure.
func (ix *Indexer) ScanLibrary(ctx context.Context, progress func(found, total int)) (source.ScanResult, error) {
	roots, err := ix.MusicRoots(ctx)
	if err != nil {
		return source.ScanResult{}, err
	}

	if len(roots) == 0 {
		return source.ScanResult{}, errNoFolders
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
//   - *[scanner.Scanner]: the scanner.
func (ix *Indexer) scanner() *scanner.Scanner {
	scan := scanner.New(ix.db)
	if ix.ff != nil {
		scan.UseFFmpeg(ix.ff)
	}

	if ix.articles != nil {
		scan.UseArticles(ix.articles)
	}

	return scan
}

// rootsOrMusic returns the music folders of the settings, or the OS music folder when the
// settings have none and that folder exists.
//
// Parameters:
//   - folders: the local.paths setting.
//   - music: the OS music folder, or "" when the OS names none.
//
// Returns:
//   - []string: the folders, or nil.
func rootsOrMusic(folders []string, music string) []string {
	if len(folders) > 0 {
		return folders
	}

	if music == "" {
		return nil
	}

	_, err := os.Stat(music)
	if err != nil {
		return nil
	}

	return []string{music}
}
