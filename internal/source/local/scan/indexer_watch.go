// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scan

import (
	"context"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// ScanAll indexes roots whole once no other scan runs, as a watch of the music folders asks at
// startup and after a change of the folders. It tells the indexer's Progress how far it has
// come. The log gets the counts, with the failed files among them. It gets each failure at warn,
// so a run at the default level shows why files were left out.
//
// Parameters:
//   - ctx: stops the wait and the scan.
//   - roots: the music folders.
//
// Returns:
//   - []string: the music folders the scan found missing, whose tracks it kept.
//   - error: the cancellation of ctx, or the count or scan failure.
func (ix *Indexer) ScanAll(ctx context.Context, roots []string) ([]string, error) {
	res, err := ix.scanWhole(ctx, roots, newMeter(ix.progress, nil))
	if err != nil {
		return nil, err
	}

	ix.log.Info().Int("added", res.Added).Int("updated", res.Updated).Int("removed", res.Removed).
		Int("failed", res.Failed).Strs("missing", res.Missing).Msg("rescanned the music folders")
	ix.logFailures(&res, zerolog.WarnLevel)
	ix.rescanned(&res)

	return res.Missing, nil
}

// ScanDirs indexes the paths that changed inside the music folder root once no other scan
// runs, as a watch of the folder asks. The log gets the counts, with the failed files among
// them, and each failure. All of it is at debug.
//
// Parameters:
//   - ctx: stops the wait and the scan.
//   - root: the music folder.
//   - paths: the folders and files that changed.
//
// Returns:
//   - []string: the music folder when the scan found it missing, whose tracks it kept.
//   - error: the cancellation of ctx, or the scan failure.
func (ix *Indexer) ScanDirs(ctx context.Context, root string, paths []string) ([]string, error) {
	res, err := ix.scanPaths(ctx, root, paths)
	if err != nil {
		return nil, err
	}

	ix.log.Debug().Str("folder", root).Int("added", res.Added).Int("updated", res.Updated).
		Int("removed", res.Removed).Int("failed", res.Failed).Msg("rescanned the paths that changed")
	ix.logFailures(&res, zerolog.DebugLevel)
	ix.rescanned(&res)

	return res.Missing, nil
}

// logFailures logs each file a rescan could not read, as gofi local scan prints them, and how
// many more failed past the errors the result keeps.
//
// Parameters:
//   - res: what the rescan found.
//   - level: the level the failures are logged at.
func (ix *Indexer) logFailures(res *source.ScanResult, level zerolog.Level) {
	for _, err := range res.Errors {
		ix.log.WithLevel(level).Err(err).Msg("could not index a file")
	}

	if more := res.Failed - len(res.Errors); more > 0 {
		ix.log.WithLevel(level).Int("more", more).Msg("more files could not be indexed")
	}
}

// rescanned tells the indexer's Scanned that a rescan changed the index, so what lists the
// local files can list them again.
//
// Parameters:
//   - res: what the rescan found.
func (ix *Indexer) rescanned(res *source.ScanResult) {
	if changedIndex(res) {
		ix.scanned(true)
	}
}

// changedIndex reports whether a scan added, changed or removed a track, which the listings
// show. A file whose header or loudness tags alone were read changes no listing.
//
// Parameters:
//   - res: what the scan found.
//
// Returns:
//   - bool: whether the index's tracks changed.
func changedIndex(res *source.ScanResult) bool {
	return res.Added+res.Updated+res.Removed > 0
}
