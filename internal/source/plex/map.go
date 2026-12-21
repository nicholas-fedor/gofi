// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source/plex/pms"
)

// plexBatch is the most rating keys one lookup of items by key names, which keeps its URL well
// within what servers and proxies accept. An album or a page of search results fits in one.
const plexBatch = 100

// fillFiles fills in the files of the tracks that have none, through one request for them all, or
// one for each 100 of them. A track the server does not have is left without a file.
//
// Parameters:
//   - ctx: bounds each call within the API timeout.
//   - tracks: the tracks, whose missing files are filled in place.
//
// Returns:
//   - error: the call failure.
func (s *server) fillFiles(ctx context.Context, tracks []pms.Metadata) error {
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

// fillStreams fills in the streams of the tracks' files.
//
// Album listings leave them out. It sends one request for every track, or one for each 100 of them.
// The streams have the bit depth, the sample rate, and the gain data of each track.
//
// Each track the server answers for with a file takes the files of its own metadata, and any other
// keeps the files it was listed with.
//
// Parameters:
//   - ctx: bounds each call within the API timeout.
//   - tracks: the tracks, whose files are replaced in place.
//
// Returns:
//   - error: the call failure.
func (s *server) fillStreams(ctx context.Context, tracks []pms.Metadata) error {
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

// lookupMedia looks the items up by rating key.
//
// A request has at most batch keys and returns the files of each item the server answers for with a
// file, matched up by rating key, since the server answers in its own order. The token goes in the
// request headers and never in the URL.
//
// Parameters:
//   - ctx: bounds each call within the API timeout.
//   - keys: the items' rating keys, or none to send no request.
//   - batch: the most keys one request names, at least 1.
//
// Returns:
//   - map[string][]pms.Media: the files of each item with one, by rating key.
//   - error: the first call failure, after which no more requests are sent.
func (s *server) lookupMedia(ctx context.Context, keys []string, batch int) (map[string][]pms.Media, error) {
	media := make(map[string][]pms.Media, len(keys))

	for chunk := range slices.Chunk(keys, max(batch, 1)) {
		found, err := withRefresh(ctx, s, func(server *pms.MediaServer) ([]pms.Metadata, error) {
			callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
			defer cancel()

			return server.Metadata(callCtx, chunk)
		})
		if err != nil {
			return nil, err
		}

		for i := range found {
			if _, ok := found[i].File(); ok {
				media[string(found[i].RatingKey)] = found[i].Media
			}
		}
	}

	return media, nil
}
