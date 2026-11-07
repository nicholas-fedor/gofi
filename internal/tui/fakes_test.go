// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// fakeBrowser is a source's browser that serves a listing from memory and records what it is
// asked, along with the error of the context each call ran under. Its calls fail with the
// context's error once the context ends, as a server's would.
type fakeBrowser struct {
	// err fails every call when set.
	err error
	// listing holds the albums, most recently added first.
	listing []catalog.Album
	// byArtist holds the albums of each artist, by the artist's Ref. A query for an artist lists
	// them, with their count as the total.
	byArtist map[string][]catalog.Album
	// tracks are the tracks AlbumTracks returns for any album.
	tracks []catalog.Track
	// queries records the album queries, in order.
	queries []catalog.AlbumQuery
	// albumCtxErrs records the error of the context of each Albums call when it was made.
	albumCtxErrs []error
	// refs records the album refs AlbumTracks was asked for, in order.
	refs []string
	// trackCtxErrs records the error of the context of each AlbumTracks call when it was made.
	trackCtxErrs []error
	// total is the total Albums reports, or [catalog.TotalUnknown].
	total int
}

// fakeBrowser serves the browsing tests.
var _ source.Browser = (*fakeBrowser)(nil)

// AlbumTracks records the call and returns the tracks.
//
// Parameters:
//   - ctx: the context, whose error is recorded.
//   - album: the album's ref, which is recorded.
//
// Returns:
//   - []catalog.Track: the tracks.
//   - error: the context's error, or err.
func (f *fakeBrowser) AlbumTracks(ctx context.Context, album string) ([]catalog.Track, error) {
	f.refs = append(f.refs, album)
	f.trackCtxErrs = append(f.trackCtxErrs, ctx.Err())

	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	if f.err != nil {
		return nil, f.err
	}

	return f.tracks, nil
}

// Albums records the query and returns its page of the listing, or of the artist's albums when
// the query names an artist.
//
// Parameters:
//   - ctx: the context, whose error is recorded.
//   - q: the page, which is recorded.
//
// Returns:
//   - catalog.Page[catalog.Album]: the page, with total as its total.
//   - error: the context's error, or err.
func (f *fakeBrowser) Albums(ctx context.Context, q catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	f.queries = append(f.queries, q)
	f.albumCtxErrs = append(f.albumCtxErrs, ctx.Err())

	if ctx.Err() != nil {
		return catalog.Page[catalog.Album]{Items: nil, Total: 0}, ctx.Err()
	}

	if f.err != nil {
		return catalog.Page[catalog.Album]{Items: nil, Total: 0}, f.err
	}

	listing, total := f.listing, f.total
	if q.Artist != "" {
		listing = f.byArtist[q.Artist]
		total = len(listing)
	}

	first := min(q.Offset, len(listing))
	last := min(first+q.Limit, len(listing))

	return catalog.Page[catalog.Album]{Items: listing[first:last], Total: total}, nil
}

// offsets returns the offsets of the album queries, in order.
//
// Returns:
//   - []int: the offsets.
func (f *fakeBrowser) offsets() []int {
	all := make([]int, 0, len(f.queries))
	for _, q := range f.queries {
		all = append(all, q.Offset)
	}

	return all
}

// listingBrowser returns a browser of length albums of the server with key that reports total.
//
// Parameters:
//   - key: the key of the source, which every album carries.
//   - length: how many albums the listing holds.
//   - total: the total Albums reports, or [catalog.TotalUnknown].
//
// Returns:
//   - *fakeBrowser: the browser.
func listingBrowser(key string, length, total int) *fakeBrowser {
	return &fakeBrowser{
		err: nil, listing: boardListing(key, length, 0, nil), byArtist: nil, tracks: nil, queries: nil,
		albumCtxErrs: nil, refs: nil, trackCtxErrs: nil, total: total,
	}
}

// refreshingBrowser is a source's browser that keeps answers as a cache does, so ctrl+r has
// something to empty. It counts the calls to Refresh and serves its calls from the fake.
type refreshingBrowser struct {
	*fakeBrowser

	// refreshes counts the calls to Refresh.
	refreshes int
}

// Refresh counts the call.
func (r *refreshingBrowser) Refresh() {
	r.refreshes++
}

// fakeThemeKeeper reads every file as imported and records the themes kept, saved and exported.
type fakeThemeKeeper struct {
	// readErr is what every read returns.
	readErr error
	// saveErr is what every save of the theme editor returns.
	saveErr error
	// keepErr is what every keep returns.
	keepErr error
	// exportErr is what every export returns.
	exportErr error
	// loadErr is what every load of the themes directory returns.
	loadErr error
	// imported is what every read gives.
	imported *theme.Imported
	// exportPath is the path every export gives.
	exportPath string
	// savePath is the path every save of the theme editor gives.
	savePath string
	// created are the themes the theme editor saved as new.
	created []*theme.Theme
	// replaced are the themes the theme editor saved over their own files.
	replaced []*theme.Theme
	// reads are the paths read.
	reads []string
	// kept are the themes kept.
	kept []*theme.Theme
	// exported are the themes exported.
	exported []*theme.Theme
	// loaded is what every load of the themes directory gives.
	loaded []*theme.Theme
	// loads is how many times the themes directory was loaded.
	loads int
}

// CreateTheme records the theme and returns savePath, or saveErr.
func (f *fakeThemeKeeper) CreateTheme(_ context.Context, th *theme.Theme) (string, error) {
	f.created = append(f.created, th)

	if f.saveErr != nil {
		return "", f.saveErr
	}

	return f.savePath, nil
}

// ReplaceTheme records the theme and returns savePath, or saveErr.
func (f *fakeThemeKeeper) ReplaceTheme(_ context.Context, th *theme.Theme) (string, error) {
	f.replaced = append(f.replaced, th)

	if f.saveErr != nil {
		return "", f.saveErr
	}

	return f.savePath, nil
}

// ExportTheme records the theme and returns exportPath, or exportErr.
func (f *fakeThemeKeeper) ExportTheme(_ context.Context, th *theme.Theme) (string, error) {
	f.exported = append(f.exported, th)

	if f.exportErr != nil {
		return "", f.exportErr
	}

	return f.exportPath, nil
}

// KeepTheme records the theme and returns keepErr.
func (f *fakeThemeKeeper) KeepTheme(_ context.Context, th *theme.Theme) error {
	f.kept = append(f.kept, th)

	return f.keepErr
}

// LoadThemes counts the load and returns loaded, with loadErr.
func (f *fakeThemeKeeper) LoadThemes(context.Context) ([]*theme.Theme, error) {
	f.loads++

	return f.loaded, f.loadErr
}

// ReadTheme records the path and returns imported, or readErr.
func (f *fakeThemeKeeper) ReadTheme(_ context.Context, path string, _ []*theme.Theme) (*theme.Imported, error) {
	f.reads = append(f.reads, path)

	if f.readErr != nil {
		return nil, f.readErr
	}

	return f.imported, nil
}
