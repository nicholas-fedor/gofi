// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tables_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// owners names, for each table, the packages under internal that may query it. Every other package
// reads and writes the table's rows through one of them.
var owners = map[string][]string{
	"albums":           {"source/local/index", "source/local/scan/scanner"},
	"episodes":         {"library/podcasts", "library/podcasts/private"},
	"favorite_owners":  {"library/favorites"},
	"favorites":        {"library/favorites"},
	"listing_version":  {"source/local/index"},
	"mirror_albums":    {"accounts/mirror"},
	"mirror_state":     {"accounts/mirror"},
	"mirror_tracks":    {"accounts/mirror"},
	"play_counts":      {"library/history"},
	"player_state":     {"playback/resume"},
	"playlist_entries": {"library/playlists"},
	"playlists":        {"library/playlists"},
	"plays":            {"library/history"},
	"podcasts":         {"library/podcasts", "library/podcasts/private"},
	"queue":            {"playback/resume"},
	"radio_stations":   {"library/stations"},
	"scrobble_links":   {"scrobble"},
	"scrobble_queue":   {"scrobble/queue"},
	"settings":         {"settings"},
	"sources":          {"accounts"},
	"tracks":           {"source/local/index", "source/local/scan/scanner"},
	"tracks_fts":       {"source/local/index", "source/local/scan/scanner"},
}

// tableName matches a table an SQL statement names, after the uppercase keyword that names it.
var tableName = regexp.MustCompile(`\b(?:FROM|JOIN|INTO|UPDATE|TABLE)\s+([a-z_]+)\b`)

// TestTablesHaveOwners covers the tables of a migrated database, each of which has the packages
// that may query it listed. SQLite's own tables and the shadow tables of the full-text index are
// left out.
func TestTablesHaveOwners(t *testing.T) {
	t.Parallel()

	db, err := store.OpenEmpty(t.Context())
	require.NoError(t, err)

	defer db.Close()

	rows, err := db.Read().QueryContext(t.Context(), `SELECT name FROM sqlite_master WHERE type = 'table'`)
	require.NoError(t, err)

	defer rows.Close()

	for rows.Next() {
		var name string
		require.NoError(t, rows.Scan(&name))

		if strings.HasPrefix(name, "sqlite_") || strings.HasPrefix(name, "tracks_fts_") {
			continue
		}

		assert.Contains(t, owners, name, "the table %s names no package that may query it", name)
	}

	require.NoError(t, rows.Err())
}

// TestTablesQueriedByOwners covers the production code under internal naming each table in SQL only
// in the packages that own it, so no package reads or writes rows that belong to another.
func TestTablesQueriedByOwners(t *testing.T) {
	t.Parallel()

	root, err := filepath.Abs(filepath.Join("..", ".."))
	require.NoError(t, err)

	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() || filepath.Ext(path) != ".go" ||
			strings.HasSuffix(path, "_test.go") || strings.Contains(path, string(filepath.Separator)+"mocks"+
			string(filepath.Separator)) {
			return walkErr
		}

		body, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}

		pkg, relErr := filepath.Rel(root, filepath.Dir(path))
		if relErr != nil {
			return relErr
		}

		for _, match := range tableName.FindAllStringSubmatch(string(body), -1) {
			allowed, ok := owners[match[1]]
			if ok && !slices.Contains(allowed, filepath.ToSlash(pkg)) {
				t.Errorf("%s queries the table %s, which %v own", path, match[1], allowed)
			}
		}

		return nil
	})
	require.NoError(t, err)
}
