// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

import (
	"context"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme/importer"
)

// RefreshingBrowser is a source's browser that keeps answers as a cache does, so ctrl+r has
// something to empty. It counts the calls to Refresh and serves its calls from the albums browser.
type RefreshingBrowser struct {
	*library.AlbumsBrowser

	// Refreshes counts the calls to Refresh.
	Refreshes int
}

// ThemeKeeper reads every file as imported and records the themes kept, saved and exported.
type ThemeKeeper struct {
	// ReadErr is what every read returns.
	ReadErr error
	// SaveErr is what every save of the theme editor returns.
	SaveErr error
	// KeepErr is what every keep returns.
	KeepErr error
	// ExportErr is what every export returns.
	ExportErr error
	// LoadErr is what every load of the themes directory returns.
	LoadErr error
	// Imported is what every read gives.
	Imported *importer.Imported
	// ExportPath is the path every export gives.
	ExportPath string
	// SavePath is the path every save of the theme editor gives.
	SavePath string
	// Created are the themes the theme editor saved as new.
	Created []*theme.Theme
	// Replaced are the themes the theme editor saved over their own files.
	Replaced []*theme.Theme
	// Reads are the paths read.
	Reads []string
	// Kept are the themes kept.
	Kept []*theme.Theme
	// Exported are the themes exported.
	Exported []*theme.Theme
	// Loaded is what every load of the themes directory gives.
	Loaded []*theme.Theme
	// Loads is how many times the themes directory was loaded.
	Loads int
}

// The fakes serve the TUI as a source's browser and as the keeper of the themes.
var (
	_ source.Browser       = (*RefreshingBrowser)(nil)
	_ assembly.ThemeKeeper = (*ThemeKeeper)(nil)
)

// Refresh counts the call.
func (r *RefreshingBrowser) Refresh() {
	r.Refreshes++
}

// CreateTheme records the theme and returns SavePath, or SaveErr.
//
// Parameters:
//   - th: the theme, which is recorded.
//
// Returns:
//   - string: SavePath.
//   - error: SaveErr.
func (f *ThemeKeeper) CreateTheme(_ context.Context, th *theme.Theme) (string, error) {
	return recorded(&f.Created, th, f.SavePath, f.SaveErr)
}

// ExportTheme records the theme and returns ExportPath, or ExportErr.
//
// Parameters:
//   - th: the theme, which is recorded.
//
// Returns:
//   - string: ExportPath.
//   - error: ExportErr.
func (f *ThemeKeeper) ExportTheme(_ context.Context, th *theme.Theme) (string, error) {
	return recorded(&f.Exported, th, f.ExportPath, f.ExportErr)
}

// KeepTheme records the theme and returns KeepErr.
//
// Parameters:
//   - th: the theme, which is recorded.
//
// Returns:
//   - error: KeepErr.
func (f *ThemeKeeper) KeepTheme(_ context.Context, th *theme.Theme) error {
	f.Kept = append(f.Kept, th)

	return f.KeepErr
}

// LoadThemes counts the load and returns Loaded, with LoadErr.
//
// Returns:
//   - []*theme.Theme: Loaded.
//   - error: LoadErr.
func (f *ThemeKeeper) LoadThemes(context.Context) ([]*theme.Theme, error) {
	f.Loads++

	return f.Loaded, f.LoadErr
}

// ReadTheme records the path and returns Imported, or ReadErr.
//
// Parameters:
//   - path: the path, which is recorded.
//
// Returns:
//   - *importer.Imported: Imported.
//   - error: ReadErr.
func (f *ThemeKeeper) ReadTheme(_ context.Context, path string, _ []*theme.Theme) (*importer.Imported, error) {
	f.Reads = append(f.Reads, path)

	if f.ReadErr != nil {
		return nil, f.ReadErr
	}

	return f.Imported, nil
}

// ReplaceTheme records the theme and returns SavePath, or SaveErr.
//
// Parameters:
//   - th: the theme, which is recorded.
//
// Returns:
//   - string: SavePath.
//   - error: SaveErr.
func (f *ThemeKeeper) ReplaceTheme(_ context.Context, th *theme.Theme) (string, error) {
	return recorded(&f.Replaced, th, f.SavePath, f.SaveErr)
}

// ListingBrowser returns a browser of length filler albums of the source with key, which reports
// total.
//
// Parameters:
//   - key: the key of the source, which every album carries.
//   - length: how many albums the listing holds.
//   - total: the total Albums reports, or [catalog.TotalUnknown].
//
// Returns:
//   - *library.AlbumsBrowser: the browser.
func ListingBrowser(key string, length, total int) *library.AlbumsBrowser {
	return &library.AlbumsBrowser{
		Err: nil, ByArtist: nil, Listing: library.AlbumListing(key, length), Tracks: nil, Queries: nil,
		AlbumCtxErrs: nil, Refs: nil, TrackCtxErrs: nil, Total: total, FailFrom: 0, Counted: false,
	}
}

// Over returns the sources of the browsers, in order: the local files, then servers named server 1
// on, keyed server:1 on. Each takes the capabilities its browser has, such as listing artists or
// a refresh.
//
// Every source has a searcher, as a [source.Connection] does. A browser that does not search gets
// one that finds nothing.
//
// Parameters:
//   - browsers: the browsers, the local files' first.
//
// Returns:
//   - []source.Connection: the sources.
func Over(browsers ...source.Browser) []source.Connection {
	srcs := make([]source.Connection, 0, len(browsers))

	for i, browser := range browsers {
		key, name := source.LocalKey, "Local"
		if i > 0 {
			key, name = "server:"+strconv.Itoa(i), "server "+strconv.Itoa(i)
		}

		// The capabilities come from the browser alone, before the source has a searcher.
		conn := library.WithCapabilities(&source.Connection{
			Player: source.Player{}, Browser: browser, Artists: nil, Tracks: nil, Lists: nil, Searcher: nil,
			Link: nil, Art: nil, Avail: nil, Refresh: nil, Test: nil, Err: nil, Key: key, Name: name, Kind: key,
			Label: "", Host: "", Sorts: nil, PlaylistSorts: nil,
			Status: source.StatusUnchecked, InSearch: true, PlaylistsOnly: false,
		})

		conn.Searcher = &library.Searcher{Reply: library.AnswerWith(0, catalog.Results{}, nil)}
		if searcher, ok := browser.(source.Searcher); ok {
			conn.Searcher = searcher
		}

		srcs = append(srcs, conn)
	}

	return srcs
}

// recorded appends a theme to the themes a call recorded, and answers the call with a path or a
// failure.
//
// Parameters:
//   - kept: the themes the call recorded so far.
//   - th: the theme.
//   - path: the path the call gives.
//   - err: the failure the call returns, or nil.
//
// Returns:
//   - string: path, or "" with a failure.
//   - error: err.
func recorded(kept *[]*theme.Theme, th *theme.Theme, path string, err error) (string, error) {
	*kept = append(*kept, th)

	if err != nil {
		return "", err
	}

	return path, nil
}
