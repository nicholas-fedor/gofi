// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/google"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
)

// googlePlaylists reads a Google account's playlists through the Data API. Liked Music comes
// first when the API has it, then Liked Videos. The playlists the user made follow, 50 to a call,
// up to the first thousand. The Data API does not document LM, so it is read by ID and listed
// only when the API gives it.
//
// Parameters:
//   - ctx: bounds the calls.
//
// Returns:
//   - []catalog.Playlist: the playlists.
//   - error: the calls' failure.
func (s *Source) googlePlaylists(ctx context.Context) ([]catalog.Playlist, error) {
	channel, err := s.session.Channel(ctx)
	if err != nil {
		return nil, fmt.Errorf("list your playlists: %w", err)
	}

	s.library.setChannel(channel.Title)

	ids := []string{links.LikedMusic}
	if channel.Likes != "" {
		ids = append(ids, channel.Likes)
	}

	liked, err := s.session.PlaylistsByID(ctx, ids...)
	if err != nil {
		return nil, fmt.Errorf("list your playlists: %w", err)
	}

	found := make([]catalog.Playlist, 0, len(liked))

	for _, id := range ids {
		at := slices.IndexFunc(liked, func(one google.Playlist) bool { return one.ID == id })
		if at < 0 {
			continue
		}

		playlist := s.accountPlaylist(id, channel.Title)

		playlist.Count = liked[at].Count
		found = append(found, playlist)

		s.thumbs.keep(id, thumbnailsOf(liked[at].Thumbnails))
	}

	for token := ""; len(found) < libraryLimit; {
		page, pageErr := s.session.Playlists(ctx, token)
		if pageErr != nil {
			return nil, fmt.Errorf("list your playlists: %w", pageErr)
		}

		for i := range page.Items {
			found = append(found, s.googlePlaylist(&page.Items[i]))
		}

		if page.Next == "" {
			break
		}

		token = page.Next
	}

	return found, nil
}

// googleTracks reads a playlist's videos through the Data API, 50 to a call, up to the first
// thousand. It reads their lengths 50 to a call too. The videos the playlist lists as private or
// deleted are left out. A video that videos.list leaves out, as it does one deleted or made
// private since, stays in the playlist under its title. It is marked unavailable, as
// [Source.Unavailable] reports.
//
// Parameters:
//   - ctx: bounds the calls.
//   - playlist: the playlist ID.
//
// Returns:
//   - []catalog.Track: the playable videos, in playlist order.
//   - error: the calls' failure, which matches [source.ErrSignIn] when signing in again fixes
//     it.
func (s *Source) googleTracks(ctx context.Context, playlist string) ([]catalog.Track, error) {
	items, err := s.googleItems(ctx, playlist)
	if err != nil {
		return nil, signedOut(err)
	}

	ids := make([]string, 0, len(items))
	for i := range items {
		ids = append(ids, items[i].Video)
	}

	lengths := map[string]time.Duration{}

	for batch := range slices.Chunk(ids, google.PageSize) {
		found, lengthErr := s.session.Durations(ctx, batch)
		if lengthErr != nil {
			return nil, signedOut(lengthErr)
		}

		maps.Copy(lengths, found)
	}

	tracks := make([]catalog.Track, 0, len(items))

	for i := range items {
		s.thumbs.keep(items[i].Video, thumbnailsOf(items[i].Thumbnails))

		if _, listed := lengths[items[i].Video]; !listed {
			s.resolver.MarkGone(items[i].Video)
		}

		tracks = append(tracks, s.googleTrack(&items[i], lengths[items[i].Video]))
	}

	return tracks, nil
}

// googleItems reads a playlist's playable videos through the Data API, 50 to a call, up to the
// first thousand.
//
// Parameters:
//   - ctx: bounds the calls.
//   - playlist: the playlist ID.
//
// Returns:
//   - []google.Item: the videos, without private and deleted ones.
//   - error: the calls' failure.
func (s *Source) googleItems(ctx context.Context, playlist string) ([]google.Item, error) {
	var items []google.Item

	for token := ""; len(items) < libraryLimit; {
		page, err := s.session.Items(ctx, playlist, token)
		if err != nil {
			return nil, fmt.Errorf("list playlist %s: %w", playlist, err)
		}

		for _, item := range page.Items {
			if links.VideoID.MatchString(item.Video) && !slices.Contains(hiddenTitles, item.Title) {
				items = append(items, item)
			}
		}

		if page.Next == "" {
			break
		}

		token = page.Next
	}

	return items, nil
}

// googlePlaylist returns a playlist the Data API lists, and remembers its thumbnails.
//
// Parameters:
//   - found: the playlist.
//
// Returns:
//   - catalog.Playlist: the playlist, whose Ref is its ID.
func (s *Source) googlePlaylist(found *google.Playlist) catalog.Playlist {
	s.thumbs.keep(found.ID, thumbnailsOf(found.Thumbnails))

	return catalog.Playlist{
		Source: s.key, Ref: found.ID, Title: firstOf(found.Title, found.ID), Owner: owner(found.Owner),
		Count: found.Count, Duration: 0,
	}
}

// googleTrack returns the track that plays a video the Data API lists. It is titled as posted,
// by its channel without the " - Topic" YouTube adds to the channels it makes for artists.
//
// Parameters:
//   - item: the video.
//   - length: its length, or 0 when unknown.
//
// Returns:
//   - catalog.Track: the track, whose Ref and AlbumRef are the video ID.
func (s *Source) googleTrack(item *google.Item, length time.Duration) catalog.Track {
	return catalog.Track{
		Source: s.key, Ref: item.Video, Title: firstOf(item.Title, item.Video), Artist: owner(item.Channel),
		Album: "", AlbumRef: item.Video, Genre: "", Format: audio.Format{}, Gain: audio.Gain{}, Year: 0,
		Disc: 0, Number: 0, Duration: length,
	}
}

// thumbnailsOf turns the Data API's images into the thumbnails the source remembers.
//
// Parameters:
//   - images: the images, the largest last.
//
// Returns:
//   - []thumbnail: the thumbnails, in the same order.
func thumbnailsOf(images []google.Thumbnail) []thumbnail {
	found := make([]thumbnail, 0, len(images))
	for _, image := range images {
		found = append(found, thumbnail{URL: image.URL, Width: image.Width, Height: image.Height})
	}

	return found
}
