// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
)

var (
	_ sources.Browser = (*Source)(nil)
	_ search.Searcher = (*Source)(nil)
)

// Albums returns one page of the podcasts as albums: the most recently added first, by title, or
// by author and then title. Podcasts have no artists of their own, so a page of an artist's
// albums is empty.
//
// Parameters:
//   - ctx: bounds the query.
//   - query: the page to return.
//
// Returns:
//   - media.Page[media.Album]: the podcasts, with how many there are.
//   - error: [media.ErrUnsupportedSort] for another order, or the query failure.
func (s *Source) Albums(ctx context.Context, query media.AlbumQuery) (media.Page[media.Album], error) {
	order, err := albumOrder(query.Sort)
	if err != nil {
		return media.Page[media.Album]{Items: nil, Total: 0}, err
	}

	if query.Artist != "" {
		return media.Page[media.Album]{Items: nil, Total: 0}, nil
	}

	all, err := podcasts.List(ctx, s.db)
	if err != nil {
		return media.Page[media.Album]{Items: nil, Total: 0}, fmt.Errorf("list podcasts: %w", err)
	}

	slices.SortStableFunc(all, order)

	albums := make([]media.Album, 0, len(all))
	for i := range all {
		albums = append(albums, albumOf(&all[i]))
	}

	first := min(max(query.Offset, 0), len(albums))
	last := min(first+max(query.Limit, 0), len(albums))

	return media.Page[media.Album]{Items: albums[first:last], Total: len(albums)}, nil
}

// AlbumTracks returns a podcast's episodes as tracks, newest first.
//
// Parameters:
//   - ctx: bounds the queries.
//   - album: the podcast's ref.
//
// Returns:
//   - []media.Track: the episodes.
//   - error: [podcasts.ErrBadRef], [podcasts.ErrNoPodcast], or the query failure.
func (s *Source) AlbumTracks(ctx context.Context, album string) ([]media.Track, error) {
	id, err := podcasts.ParseRef(album)
	if err != nil {
		return nil, fmt.Errorf("list episodes: %w", err)
	}

	podcast, err := podcasts.Get(ctx, s.db, id)
	if err != nil {
		return nil, fmt.Errorf("list episodes: %w", err)
	}

	episodes, err := podcasts.Episodes(ctx, s.db, podcast.ID, 0)
	if err != nil {
		return nil, fmt.Errorf("list episodes: %w", err)
	}

	tracks := make([]media.Track, 0, len(episodes))
	for i := range episodes {
		tracks = append(tracks, trackOf(&podcast, &episodes[i]))
	}

	return tracks, nil
}

// Search returns up to limit podcasts whose title or author holds every word of query, as
// albums, and up to limit episodes whose title does, as tracks, newest first. The database
// answers, so a search never reaches a host.
//
// Parameters:
//   - ctx: bounds the queries.
//   - query: the words to match.
//   - limit: the most albums and the most tracks to return.
//
// Returns:
//   - media.Results: the matches.
//   - error: the query failure.
func (s *Source) Search(ctx context.Context, query string, limit int) (media.Results, error) {
	found, err := podcasts.SearchPodcasts(ctx, s.db, query, limit)
	if err != nil {
		return noResults(), fmt.Errorf("search podcasts: %w", err)
	}

	episodes, err := podcasts.SearchEpisodes(ctx, s.db, query, limit)
	if err != nil {
		return noResults(), fmt.Errorf("search episodes: %w", err)
	}

	results := noResults()

	for i := range found {
		results.Albums = append(results.Albums, albumOf(&found[i]))
	}

	owners := map[int64]podcasts.Podcast{}

	for i := range episodes {
		owner, ok := owners[episodes[i].PodcastID]
		if !ok {
			owner, err = podcasts.Get(ctx, s.db, episodes[i].PodcastID)
			if err != nil {
				return noResults(), fmt.Errorf("search episodes: %w", err)
			}

			owners[owner.ID] = owner
		}

		results.Tracks = append(results.Tracks, trackOf(&owner, &episodes[i]))
	}

	return results, nil
}

// albumOf returns the album a podcast lists as.
//
// Parameters:
//   - podcast: the podcast.
//
// Returns:
//   - media.Album: the album, whose ref is the podcast's ID.
func albumOf(podcast *podcasts.Podcast) media.Album {
	return media.Album{
		Added: podcast.Added, Source: sources.PodcastKey, Ref: podcasts.Ref(podcast.ID), Title: podcast.Title,
		Artist: podcast.Author, Genre: "", Year: 0, Tracks: podcast.Episodes, Duration: 0,
	}
}

// albumOrder returns how podcasts sort for an album order.
//
// Parameters:
//   - order: the order asked for.
//
// Returns:
//   - func(a, b podcasts.Podcast) int: the comparison.
//   - error: [media.ErrUnsupportedSort] for an order podcasts do not sort by.
func albumOrder(order media.AlbumSort) (func(a, b podcasts.Podcast) int, error) {
	byTitle := func(a, b podcasts.Podcast) int {
		return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
	}

	switch order {
	case media.SortAdded:
		return func(a, b podcasts.Podcast) int { return b.Added.Compare(a.Added) }, nil
	case media.SortName:
		return byTitle, nil
	case media.SortArtist:
		return func(a, b podcasts.Podcast) int {
			return cmp.Or(strings.Compare(strings.ToLower(a.Author), strings.ToLower(b.Author)), byTitle(a, b))
		}, nil
	case media.SortYear, media.SortPlays, media.SortRandom:
		return nil, fmt.Errorf("%w: %s", media.ErrUnsupportedSort, order)
	default:
		return nil, fmt.Errorf("%w: %s", media.ErrUnsupportedSort, order)
	}
}

// trackOf returns the track an episode lists as, with the same details as its queue item.
//
// Parameters:
//   - podcast: the episode's podcast.
//   - episode: the episode.
//
// Returns:
//   - media.Track: the track, whose ref is the episode's ID.
func trackOf(podcast *podcasts.Podcast, episode *podcasts.Episode) media.Track {
	item := podcasts.Item(podcast, episode)

	return media.Track{
		Source: item.Source, Ref: item.Ref, Title: item.Title, Artist: item.Artist, Album: item.Album,
		AlbumRef: item.AlbumRef, Genre: "", Format: item.Format, Gain: item.Gain, Year: item.Year, Disc: 0, Number: 0,
		Duration: item.Duration,
	}
}

// noResults returns search results with no match of any kind.
//
// Returns:
//   - media.Results: the empty results.
func noResults() media.Results {
	return media.Results{Artists: nil, Albums: nil, Tracks: nil, Playlists: nil}
}
