// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scan

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/adrg/xdg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local/index"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// indexerHeard is what the hooks of an indexer heard, in order.
type indexerHeard struct {
	// progress are the percentages Progress heard, each with whether the scan ran.
	progress []meterReport
	// scanned are the changes Scanned heard.
	scanned []bool
}

// meterReport is one report of how far a scan has come.
type meterReport struct {
	// percent is how far the scan has come.
	percent int
	// running reports whether the scan runs.
	running bool
}

// TestMain runs the tests with the home and XDG directories in a temporary directory. The music
// folders the indexer reads from ~ and the OS music folder are then never the user's own.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// indexerFixture returns an indexer over a fresh database, which records what its hooks hear.
// It also returns a music folder in the test home holding the fixture tree, removed when the test
// ends. It is called once per top-level test.
//
// Parameters:
//   - t: the test.
//   - opts: changes the indexer's options before it is made, or nil.
//
// Returns:
//   - *Indexer: the indexer.
//   - *indexerHeard: what its hooks heard.
//   - *store.Store: the database.
//   - string: the music folder.
func indexerFixture(t *testing.T, opts func(*IndexerOptions)) (*Indexer, *indexerHeard, *store.Store, string) {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	// The folder is in the test home, unlike t.TempDir, which lets a ~ path refer to it. Each
	// test gets its own.
	music := filepath.Join(xdg.Home, "music-"+t.Name())
	t.Cleanup(func() { _ = os.RemoveAll(music) })

	tree := filepath.Join(music, "tree")
	require.NoError(t, os.CopyFS(tree, os.DirFS(filepath.Join("testdata", "music"))))

	heard := &indexerHeard{progress: nil, scanned: nil}
	options := IndexerOptions{
		DB: db, Settings: settings.New(db, settings.Builtin()), FFmpeg: nil, Log: nil,
		Progress: func(percent int, running bool) {
			heard.progress = append(heard.progress, meterReport{percent: percent, running: running})
		},
		Scanned: func(changed bool) { heard.scanned = append(heard.scanned, changed) },
	}

	if opts != nil {
		opts(&options)
	}

	return NewIndexer(&options), heard, db, tree
}

// homePath returns path with ~ in place of the test home, as the first run shows a folder.
//
// Parameters:
//   - t: the test.
//   - path: a path under the test home.
//
// Returns:
//   - string: the path from ~.
func homePath(t *testing.T, path string) string {
	t.Helper()

	rest, err := filepath.Rel(xdg.Home, path)
	require.NoError(t, err)

	return filepath.Join("~", rest)
}

// TestIndexerCountFiles covers counting a folder given under ~, as the first run shows it, and
// a folder that is not there counting as missing.
func TestIndexerCountFiles(t *testing.T) {
	t.Parallel()

	indexer, _, _, tree := indexerFixture(t, nil)
	short := homePath(t, tree)

	found, err := indexer.CountFiles(t.Context(), []string{short, "/no/such/folder", ""})
	require.NoError(t, err)
	assert.Equal(t, 5, found.Files)
	assert.Equal(t, []string{"", "/no/such/folder"}, found.Missing)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = indexer.CountFiles(ctx, []string{short})
	require.ErrorIs(t, err, context.Canceled)
}

// TestIndexerKeepAndScan covers keeping the folders, which the setting stores expanded and
// Folders reads back. It also covers the first run's scan of them, which indexes their albums
// for the local files and which no hook hears.
func TestIndexerKeepAndScan(t *testing.T) {
	t.Parallel()

	indexer, heard, db, tree := indexerFixture(t, nil)
	ctx := t.Context()

	require.NoError(t, indexer.KeepFolders(ctx, []string{homePath(t, tree)}))

	kept, err := indexer.Folders(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{tree}, kept)

	res, err := indexer.Scan(ctx)
	require.NoError(t, err)
	assert.Positive(t, res.Added)
	assert.Empty(t, heard.progress)
	assert.Empty(t, heard.scanned)

	page, err := index.NewCatalog(db, source.LocalKey).Albums(ctx, catalog.AlbumQuery{
		Sort: catalog.SortAdded, Artist: "", Offset: 0, Limit: 10,
	})
	require.NoError(t, err)
	assert.NotEmpty(t, page.Items)

	require.Error(t, indexer.KeepFolders(ctx, []string{""}))

	require.NoError(t, db.Close())

	_, err = indexer.Scan(ctx)
	require.Error(t, err)

	_, err = indexer.Folders(ctx)
	require.Error(t, err)
}

// TestIndexerScanLibrary covers the scan gofi local scan asks for:
//   - its progress counted against the files the count found. Progress hears it from 0 to 100
//     percent before Scanned hears the scan changed the index.
//   - a second scan that finds nothing new.
//   - a scan refused while one runs, which nothing hears.
//   - the first run's scan refused alike.
//   - no music folders to scan when none are set and the OS music folder is not there.
func TestIndexerScanLibrary(t *testing.T) {
	t.Parallel()

	indexer, heard, _, tree := indexerFixture(t, nil)
	ctx := t.Context()

	require.NoError(t, indexer.KeepFolders(ctx, []string{tree}))

	var found, total, reports int

	res, err := indexer.ScanLibrary(ctx, func(at, of int) { found, total, reports = at, of, reports+1 })
	require.NoError(t, err)
	assert.Positive(t, res.Added)
	assert.Positive(t, total)
	assert.Equal(t, total, found, "the scan came to every file the count found")
	assert.Equal(t, res.Added+res.Failed, reports, "one report per audio file")
	require.GreaterOrEqual(t, len(heard.progress), 2)
	assert.Equal(t, meterReport{percent: 0, running: true}, heard.progress[0])
	assert.Equal(t, meterReport{percent: fullPercent, running: false}, heard.progress[len(heard.progress)-1])
	assert.Equal(t, []bool{true}, heard.scanned)
	require.True(t, indexer.turn.take(), "the scan let go of its turn")
	indexer.turn.done()

	_, err = indexer.ScanLibrary(ctx, nil)
	require.NoError(t, err)
	assert.Equal(t, []bool{true, false}, heard.scanned, "the files are indexed already")

	require.True(t, indexer.turn.take())

	heard.progress, heard.scanned = nil, nil

	_, err = indexer.ScanLibrary(ctx, nil)
	require.ErrorIs(t, err, errScanning)
	assert.Empty(t, heard.progress)
	assert.Empty(t, heard.scanned)

	_, err = indexer.Scan(ctx)
	require.ErrorIs(t, err, errScanning)

	indexer.turn.done()

	res, err = indexer.Scan(ctx)
	require.NoError(t, err)
	assert.Positive(t, res.Unchanged, "the first run's scan counts nothing first")

	require.NoError(t, indexer.KeepFolders(ctx, nil))

	_, err = indexer.ScanLibrary(ctx, nil)
	require.ErrorIs(t, err, errNoFolders, "the test's OS music folder is not there")
}

// TestIndexerQuiet covers an indexer whose hooks and logger are nil, as gofi local scan builds
// it without a running gofi. It scans all the same.
func TestIndexerQuiet(t *testing.T) {
	t.Parallel()

	indexer, _, _, tree := indexerFixture(t, func(opts *IndexerOptions) { opts.Progress, opts.Scanned = nil, nil })
	require.NoError(t, indexer.KeepFolders(t.Context(), []string{tree}))

	res, err := indexer.ScanLibrary(t.Context(), nil)
	require.NoError(t, err)
	assert.Positive(t, res.Added)

	missing, err := indexer.ScanAll(t.Context(), []string{tree})
	require.NoError(t, err)
	assert.Empty(t, missing)
}

// TestMusicRoots covers the music folders. Those are the folders of the settings, the OS music
// folder when the settings have none and that folder exists, and none when it does not. It also
// covers settings that cannot be read.
func TestMusicRoots(t *testing.T) {
	t.Parallel()

	indexer, _, db, tree := indexerFixture(t, nil)
	ctx := t.Context()

	roots, err := indexer.MusicRoots(ctx)
	require.NoError(t, err)
	assert.Empty(t, roots, "the test's OS music folder is not there")

	indexer.music = tree

	roots, err = indexer.MusicRoots(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{tree}, roots)

	indexer.music = ""
	require.NoError(t, indexer.KeepFolders(ctx, []string{tree}))

	roots, err = indexer.MusicRoots(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{tree}, roots)

	require.NoError(t, db.Close())

	_, err = indexer.MusicRoots(ctx)
	require.ErrorContains(t, err, "read local.paths")
}

// TestIndexerExpand covers turning the paths a command names into the files to queue. A file
// stays as named, even one no scan would read. A folder stands for the files a scan of it would
// read. A path that is not there fails, and so do paths that name no audio file.
func TestIndexerExpand(t *testing.T) {
	t.Parallel()

	indexer, _, _, tree := indexerFixture(t, nil)
	notes := filepath.Join(tree, "Loose", "notes.txt")

	files, err := indexer.Expand(t.Context(), []string{notes, filepath.Join(tree, "Massive Attack")})
	require.NoError(t, err)
	assert.Equal(t, []string{
		notes, filepath.Join(tree, "Massive Attack", "Mezzanine", "01 Angel.flac"),
		filepath.Join(tree, "Massive Attack", "Mezzanine", "03 Teardrop.mp3"),
	}, files)

	_, err = indexer.Expand(t.Context(), []string{filepath.Join(tree, "gone.flac")})
	require.ErrorIs(t, err, fs.ErrNotExist)

	_, err = indexer.Expand(t.Context(), []string{t.TempDir()})
	require.ErrorIs(t, err, errNoAudio)
}

// TestRootsOrMusic covers the music folders. Those are the folders of the settings, or else the
// OS music folder when it exists. It also covers none when the OS has no music folder or the
// folder does not exist.
func TestRootsOrMusic(t *testing.T) {
	t.Parallel()

	music := t.TempDir()
	gone := filepath.Join(t.TempDir(), "Music")

	// tests lists each setting and OS music folder with the folders a scan indexes.
	tests := []struct {
		// name names the case.
		name string
		// music is the OS music folder.
		music string
		// folders is the local.paths setting.
		folders []string
		// want is the folders scanned.
		want []string
	}{
		{name: "set", folders: []string{"/srv/music"}, music: music, want: []string{"/srv/music"}},
		{name: "os folder", folders: nil, music: music, want: []string{music}},
		{name: "os folder not there", folders: nil, music: gone, want: nil},
		{name: "no os folder", folders: nil, music: "", want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, rootsOrMusic(tt.folders, tt.music))
		})
	}
}
