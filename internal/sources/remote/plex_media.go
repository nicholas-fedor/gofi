// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
)

// plexBatch is the most rating keys one lookup of items by key names, which keeps its URL well
// within what servers and proxies accept. An album or a page of search results fits in one.
const plexBatch = 100

// fillFiles fills in the files of the tracks that have none, through one request for all of
// them, or one for each plexBatch of them. A track the server no longer has stays without a
// file.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//   - tracks: the tracks, whose missing files are filled in place.
//
// Returns:
//   - error: the call failure.
func (s *plexServer) fillFiles(ctx context.Context, tracks []plex.Metadata) error {
	var keys []string

	for i := range tracks {
		if _, ok := tracks[i].File(); !ok {
			keys = append(keys, string(tracks[i].RatingKey))
		}
	}

	media, err := s.lookupMedia(ctx, keys, plexBatch)
	if err != nil {
		return err
	}

	for i := range tracks {
		if _, ok := tracks[i].File(); !ok {
			tracks[i].Media = media[string(tracks[i].RatingKey)]
		}
	}

	return nil
}

// fillStreams fills in the streams of the tracks' files, which album listings leave out, through
// one request for every track, or one for each plexBatch of them. The streams carry the bit
// depth, the sample rate and the gain data of each track. Each track the server answers for with
// a file takes the files of its own metadata, and any other keeps the files it was listed with.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//   - tracks: the tracks, whose files are replaced in place.
//
// Returns:
//   - error: the call failure.
func (s *plexServer) fillStreams(ctx context.Context, tracks []plex.Metadata) error {
	keys := make([]string, 0, len(tracks))

	for i := range tracks {
		if tracks[i].RatingKey != "" {
			keys = append(keys, string(tracks[i].RatingKey))
		}
	}

	media, err := s.lookupMedia(ctx, keys, plexBatch)
	if err != nil {
		return err
	}

	for i := range tracks {
		if files, ok := media[string(tracks[i].RatingKey)]; ok {
			tracks[i].Media = files
		}
	}

	return nil
}

// lookupMedia looks the items up by rating key, batch keys to a request, and returns the files of
// each item the server answers for with a file. The server answers in its own order, so the
// files are matched up by rating key. The token goes in the request headers, never in the URL.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//   - keys: the items' rating keys. None sends no request.
//   - batch: the most keys one request names, at least 1.
//
// Returns:
//   - map[string][]plex.Media: the files of each item with one, by rating key.
//   - error: the first call failure, after which no more requests are sent.
func (s *plexServer) lookupMedia(ctx context.Context, keys []string, batch int) (map[string][]plex.Media, error) {
	media := make(map[string][]plex.Media, len(keys))

	for chunk := range slices.Chunk(keys, max(batch, 1)) {
		found, err := plex.WithRefresh(ctx, s, func(server *plex.Server) ([]plex.Metadata, error) {
			callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
			defer cancel()

			return server.Metadata(callCtx, chunk)
		})
		if err != nil {
			return nil, err //nolint:wrapcheck // The caller names the source.
		}

		for i := range found {
			if _, ok := found[i].File(); ok {
				media[string(found[i].RatingKey)] = found[i].Media
			}
		}
	}

	return media, nil
}
