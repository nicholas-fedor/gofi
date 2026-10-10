// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// Searching.
const (
	// searchLimit is the most results of each kind one search asks for.
	searchLimit = 50
	// playlistGrace is how much longer the playlist search may take once the video search has
	// answered, so a slow playlist search never holds the videos back.
	playlistGrace = time.Second
)

// Search finds the videos and the playlists that match query, in YouTube's order: the videos
// through yt-dlp's ytsearch, and the playlists through YouTube's search page with its playlist
// filter, at the same time. YouTube Music's own search gives yt-dlp each song's ID and title
// alone, without its artist, length or thumbnail, so YouTube's search serves both. A failed or
// slow playlist search leaves the videos found.
//
// Parameters:
//   - ctx: bounds the runs.
//   - query: the words to match, as the user typed them.
//   - limit: the most videos and the most playlists to return, at most 50.
//
// Returns:
//   - sources.Results: the videos as tracks, and the playlists.
//   - error: the video search's failure.
func (s *Source) Search(ctx context.Context, query string, limit int) (sources.Results, error) {
	query = cleanQuery(query)
	if query == "" || limit < 1 {
		return sources.Results{}, nil
	}

	limit = min(limit, searchLimit)

	listCtx, stopLists := context.WithCancel(ctx)
	defer stopLists()

	var (
		wg        sync.WaitGroup
		playlists []sources.Playlist
	)

	wg.Go(func() {
		listing, err := s.list(listCtx, s.args.playlistSearch(query, limit))
		if err == nil {
			playlists = listing.playlists(s.key)
		}
	})

	listing, err := s.list(ctx, s.args.search(query, limit))

	grace := time.AfterFunc(playlistGrace, stopLists)
	defer grace.Stop()

	wg.Wait()

	if err != nil {
		return sources.Results{}, fmt.Errorf("search: %w", err)
	}

	return sources.Results{
		Artists: nil, Albums: nil, Tracks: listing.tracks(s.key, s.locked()), Playlists: playlists,
	}, nil
}

// Link reads what a YouTube or YouTube Music link names: a video, or a playlist, a mix or an
// album, with the video it names to start from.
//
// Parameters:
//   - ctx: bounds the run.
//   - raw: the link, such as https://youtu.be/dQw4w9WgXcQ or
//     https://music.youtube.com/playlist?list=OLAK5uy_example.
//
// Returns:
//   - []sources.Track: the playable videos the link names, in order.
//   - int: the index of the track to play first: the linked video in a playlist, or 0.
//   - error: [ErrNotYouTube], or the run's failure.
func (s *Source) Link(ctx context.Context, raw string) ([]sources.Track, int, error) {
	found, err := parseLink(raw)
	if err != nil {
		return nil, 0, err
	}

	if found.playlist == "" {
		track, videoErr := s.video(ctx, found)
		if videoErr != nil {
			return nil, 0, videoErr
		}

		return []sources.Track{track}, 0, nil
	}

	listing, err := s.list(ctx, s.args.playlist(found.page()))
	if err != nil {
		return nil, 0, fmt.Errorf("read link: %w", err)
	}

	tracks := listing.tracks(s.key, s.locked())
	start := max(slices.IndexFunc(tracks, func(track sources.Track) bool { return track.Ref == found.video }), 0)

	return tracks, start, nil
}

// video reads the metadata of one video.
//
// Parameters:
//   - ctx: bounds the run.
//   - found: the link's target, a video.
//
// Returns:
//   - sources.Track: the video as a track.
//   - error: [ErrUnavailable] for a video that cannot play, [ErrBadOutput], or the run's
//     failure.
func (s *Source) video(ctx context.Context, found target) (sources.Track, error) {
	out, err := s.runner.output(ctx, s.args.video(found.page()))
	if err != nil {
		return sources.Track{}, fmt.Errorf("read link: %w", err)
	}

	video, err := decodeEntry(lastLine(out))
	if err != nil {
		return sources.Track{}, fmt.Errorf("read link: %w", err)
	}

	if !video.isVideo(s.locked()) {
		return sources.Track{}, fmt.Errorf("read link: %w: %s", ErrUnavailable, found.video)
	}

	s.thumbs.keep(video.ID, video.Thumbnails)

	return video.track(s.key), nil
}

// playlists returns the playlists of a flat listing, in order.
//
// Parameters:
//   - key: the key of the source that lists them.
//
// Returns:
//   - []sources.Playlist: the playlists.
func (e *entry) playlists(key string) []sources.Playlist {
	found := make([]sources.Playlist, 0, len(e.Entries))

	for i := range e.Entries {
		if e.Entries[i].isPlaylist() {
			found = append(found, e.Entries[i].playlist(key))
		}
	}

	return found
}
