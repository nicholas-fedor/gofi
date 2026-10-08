// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
)

// plexSection is one music library and its place in the source's track list.
type plexSection struct {
	// key identifies the section.
	key string
	// start is the offset of the section's first track in the source's list.
	start int
	// total is the number of tracks in the section.
	total int
}

// Plex sync tuning. Plex Media Server answers library listings one at a time, so parallel page
// requests only queue behind each other: on a 97,000-track library, four 500-track pages in
// flight fetched 5,000 tracks in 3.3 s, and one 1,000-track page at a time in 2.0 s.
const (
	// plexPageSize is how many tracks one request asks for.
	plexPageSize = 1000
	// plexWorkers is how many page requests are in flight at once.
	plexWorkers = 1
)

// Page returns up to size tracks from offset on, across every music library.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//   - offset: how many tracks to skip.
//   - size: the page size.
//
// Returns:
//   - []library.Track: the tracks.
//   - error: the request failure.
func (s *plexServer) Page(ctx context.Context, offset, size int) ([]library.Track, error) {
	layout, err := s.sectionLayout(ctx)
	if err != nil {
		return nil, err
	}

	var tracks []library.Track

	for _, section := range layout {
		if len(tracks) == size {
			break
		}

		page, pageErr := s.sectionPage(ctx, section, offset, size-len(tracks))
		if pageErr != nil {
			return nil, pageErr
		}

		tracks = append(tracks, page...)
		offset = max(offset, section.start) + len(page)
	}

	return tracks, nil
}

// Paging returns one large page at a time, which Plex Media Server answers fastest.
//
// Returns:
//   - Paging: the paging.
func (s *plexServer) Paging() Paging {
	return Paging{Size: plexPageSize, Workers: plexWorkers}
}

// sectionLayout lists the music libraries with their track counts, once per sync.
//
// Parameters:
//   - ctx: bounds the calls.
//
// Returns:
//   - []plexSection: the libraries in order, with their offsets.
//   - error: the call failure.
func (s *plexServer) sectionLayout(ctx context.Context) ([]plexSection, error) {
	// Parallel pages all need the layout. One builds it, and the rest wait instead of sending
	// the same slow listing again.
	s.layoutMu.Lock()
	defer s.layoutMu.Unlock()

	s.mu.Lock()

	layout := s.layout
	s.mu.Unlock()

	if layout != nil {
		return layout, nil
	}

	sections, err := plex.WithRefresh(ctx, s, func(server *plex.Server) ([]plex.Section, error) {
		callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
		defer cancel()

		return server.MusicSections(callCtx)
	})
	if err != nil {
		return nil, err //nolint:wrapcheck // The caller names the source.
	}

	layout = make([]plexSection, 0, len(sections))

	start := 0

	for _, section := range sections {
		total, countErr := plex.WithRefresh(ctx, s, func(server *plex.Server) (int, error) {
			// A page of one is enough to read the total. A page of none can mean no limit.
			callCtx, cancel := context.WithTimeout(ctx, listTimeout)
			defer cancel()

			_, count, tracksErr := server.Tracks(callCtx, section.Key, 0, 1)
			if tracksErr != nil {
				return 0, fmt.Errorf("count tracks: %w", tracksErr)
			}

			return count, nil
		})
		if countErr != nil {
			return nil, countErr //nolint:wrapcheck // The caller names the source.
		}

		layout = append(layout, plexSection{key: section.Key, start: start, total: total})

		start += total
	}

	s.mu.Lock()

	s.layout = layout
	s.mu.Unlock()

	return layout, nil
}

// sectionPage returns up to want tracks of one music library, from the source-wide offset on.
//
// Parameters:
//   - ctx: bounds the calls.
//   - section: the library and its place in the source's list.
//   - offset: the source-wide offset to start at, which may lie before the library.
//   - want: the most tracks to return.
//
// Returns:
//   - []library.Track: the tracks, none when offset lies past the library.
//   - error: the request failure.
func (s *plexServer) sectionPage(ctx context.Context, section plexSection, offset, want int) ([]library.Track, error) {
	var tracks []library.Track

	offset = max(offset, section.start)

	for len(tracks) < want && offset < section.start+section.total {
		local, count := offset-section.start, min(want-len(tracks), section.start+section.total-offset)

		page, err := plex.WithRefresh(ctx, s, func(server *plex.Server) ([]plex.Track, error) {
			callCtx, cancel := context.WithTimeout(ctx, listTimeout)
			defer cancel()

			items, _, tracksErr := server.Tracks(callCtx, section.key, local, count)
			if tracksErr != nil {
				return nil, fmt.Errorf("list tracks: %w", tracksErr)
			}

			return items, nil
		})
		if err != nil {
			return nil, err //nolint:wrapcheck // The caller names the source.
		}

		if len(page) == 0 {
			break
		}

		for i := range page {
			tracks = append(tracks, plexTrack(&page[i]))
		}

		offset += len(page)
	}

	return tracks, nil
}

// plexTrack turns a Plex track into a library track. A track without a file keeps its rating
// key as its reference, so it is listed but cannot play.
//
// Parameters:
//   - track: the Plex track.
//
// Returns:
//   - library.Track: the track, without the source fields that SyncSource sets.
func plexTrack(track *plex.Track) library.Track {
	ref, codec, size := "item:"+string(track.RatingKey), audio.CodecUnknown, int64(0)

	if part, ok := track.File(); ok {
		ref, codec, size = part.Key, audio.CodecForName("."+part.Container), part.Size
	}

	return library.Track{
		ModTime:     track.Added(),
		Path:        "",
		Root:        "",
		Ref:         ref,
		Title:       track.Title,
		Artist:      track.Artist(),
		Album:       track.ParentTitle,
		AlbumArtist: track.GrandparentTitle,
		Genre:       "",
		Codec:       codec.String(),
		ID:          0,
		SourceID:    0,
		Size:        size,
		Duration:    track.Length(),
		TrackNo:     track.Index,
		DiscNo:      track.ParentIndex,
		Year:        track.ReleaseYear(),
	}
}
