// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/google"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
)

// The titles of the playlists YouTube keeps for every signed-in account, and the prefix of the
// IDs its listing of the user's playlists gives.
const (
	// likedMusicTitle is what the listing calls LikedMusic.
	likedMusicTitle = "Liked Music"
	// likedVideosTitle is what the listing calls LikedVideos.
	likedVideosTitle = "Liked Videos"
	// watchLaterTitle is what the listing calls WatchLater.
	watchLaterTitle = "Watch later"
	// historyTitle is what the listing calls History.
	historyTitle = "History"
	// browsePrefix starts the IDs YouTube's listing of the user's playlists may give, VLPL… for
	// PL….
	browsePrefix = "VL"
)

// accountPlaylist returns one of the playlists YouTube keeps for every signed-in account.
//
// Parameters:
//   - id: [links.LikedMusic], [links.LikedVideos], [links.WatchLater] or [links.History].
//   - owner: the account's name, or "".
//
// Returns:
//   - catalog.Playlist: the playlist, of unknown size.
func (s *service) accountPlaylist(id, owner string) catalog.Playlist {
	return catalog.Playlist{
		Source: s.key, Ref: id, Title: accountTitle(id), Owner: owner, Count: 0, Duration: 0, Smart: false,
		ReadOnly: false,
	}
}

// feedPlaylists reads the playlists of the user's YouTube session through yt-dlp: Liked Music,
// Liked Videos, Watch later and History, with the sizes the listing gives them, then the rest.
//
// Parameters:
//   - ctx: bounds the run.
//
// Returns:
//   - []catalog.Playlist: the playlists.
//   - error: the run's failure.
func (s *service) feedPlaylists(ctx context.Context) ([]catalog.Playlist, error) {
	args, err := s.args()
	if err != nil {
		return nil, err
	}

	listing, err := s.list(ctx, args.Playlist(links.FeedPage))
	if err != nil {
		return nil, fmt.Errorf("list your playlists: %w", err)
	}

	kept := []catalog.Playlist{
		s.accountPlaylist(links.LikedMusic, ""), s.accountPlaylist(links.LikedVideos, ""),
		s.accountPlaylist(links.WatchLater, ""), s.accountPlaylist(links.History, ""),
	}
	found := make([]catalog.Playlist, 0, len(listing.Entries))
	seen := map[string]bool{}

	for i := range listing.Entries {
		item := &listing.Entries[i]

		id, ok := item.feedID()
		if !ok || seen[id] {
			continue
		}

		seen[id] = true
		s.thumbs.keep(id, item.Thumbnails)

		playlist := item.playlist(s.key)

		playlist.Ref, playlist.Title = id, firstOf(playlist.Title, id)

		if at := slices.IndexFunc(kept, func(one catalog.Playlist) bool { return one.Ref == id }); at >= 0 {
			kept[at].Count, kept[at].Owner = playlist.Count, playlist.Owner

			continue
		}

		found = append(found, playlist)
	}

	return slices.Concat(kept, found), nil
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
func (s *service) googleItems(ctx context.Context, playlist string) ([]google.Item, error) {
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
func (s *service) googlePlaylist(found *google.Playlist) catalog.Playlist {
	s.thumbs.keep(found.ID, thumbnailsOf(found.Thumbnails))

	return catalog.Playlist{
		Source: s.key, Ref: found.ID, Title: firstOf(found.Title, found.ID), Owner: owner(found.Owner),
		Count: found.Count, Duration: 0,
		Smart: false, ReadOnly: false,
	}
}

// googleListing reads a Google account's listing, with the playlists only browser cookies reach
// when the source reads them too.
//
// An account without a YouTube channel has no playlists of its own. When the source reads
// browser cookies, the whole listing then comes from the browser's YouTube session through
// yt-dlp, since that session can be the channel's, such as a Brand Account's.
//
// Parameters:
//   - ctx: bounds the calls and the run.
//
// Returns:
//   - []catalog.Playlist: the playlists.
//   - map[string]bool: the refs of the playlists whose videos the Data API reads.
//   - error: the calls' or the run's failure.
func (s *service) googleListing(ctx context.Context) ([]catalog.Playlist, map[string]bool, error) {
	channel, err := s.session.Channel(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("list your playlists: %w", err)
	}

	s.library.setChannel(channel.Title)

	if channel.Title == "" && s.login.Cookies != nil {
		all, feedErr := s.feedPlaylists(ctx)
		if feedErr != nil {
			return nil, nil, feedErr
		}

		return all, map[string]bool{}, nil
	}

	all, err := s.googlePlaylists(ctx, &channel)
	if err != nil {
		return nil, nil, err
	}

	api := make(map[string]bool, len(all))
	for i := range all {
		api[all[i].Ref] = true
	}

	if s.login.Cookies != nil {
		all = s.withCookieLists(all)
	}

	return all, api, nil
}

// googlePlaylists reads a Google account's playlists through the Data API. Liked Music comes
// first when the API has it, then Liked Videos. The playlists the user made follow, 50 to a call,
// up to the first thousand. The Data API does not document LM, so it is read by ID and listed
// only when the API gives it.
//
// Parameters:
//   - ctx: bounds the calls.
//   - channel: the account's channel.
//
// Returns:
//   - []catalog.Playlist: the playlists.
//   - error: the calls' failure.
func (s *service) googlePlaylists(ctx context.Context, channel *google.Channel) ([]catalog.Playlist, error) {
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

// googleTrack returns the track that plays a video the Data API lists. It is titled as posted,
// by its channel without the " - Topic" YouTube adds to the channels it makes for artists.
//
// Parameters:
//   - item: the video.
//   - length: its length, or 0 when unknown.
//
// Returns:
//   - catalog.Track: the track, whose Ref and AlbumRef are the video ID.
func (s *service) googleTrack(item *google.Item, length time.Duration) catalog.Track {
	return catalog.Track{
		Source: s.key, Ref: item.Video, Title: firstOf(item.Title, item.Video), Artist: owner(item.Channel),
		ArtistRef: "", Album: "", AlbumRef: item.Video, Genre: "", Format: audio.Format{}, Gain: audio.Gain{}, Year: 0,
		Disc: 0, Number: 0, Duration: length,
	}
}

// googleTracks reads a playlist's videos through the Data API, 50 to a call, up to the first
// thousand. It reads their lengths 50 to a call too. The videos the playlist lists as private or
// deleted are left out. A video that videos.list leaves out, as it does one deleted or made
// private since, stays in the playlist under its title. It is marked unavailable, as
// [resolve.Resolver.Unavailable] reports.
//
// Parameters:
//   - ctx: bounds the calls.
//   - playlist: the playlist ID.
//
// Returns:
//   - []catalog.Track: the playable videos, in playlist order.
//   - error: the calls' failure, which matches [source.ErrSignIn] when signing in again fixes
//     it.
func (s *service) googleTracks(ctx context.Context, playlist string) ([]catalog.Track, error) {
	items, err := s.googleItems(ctx, playlist)
	if err != nil {
		return nil, source.MarkSignIn(err, google.ErrSignedOut)
	}

	ids := make([]string, 0, len(items))
	for i := range items {
		ids = append(ids, items[i].Video)
	}

	lengths := map[string]time.Duration{}

	for batch := range slices.Chunk(ids, google.PageSize) {
		found, lengthErr := s.session.Durations(ctx, batch)
		if lengthErr != nil {
			return nil, source.MarkSignIn(lengthErr, google.ErrSignedOut)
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

// feedID returns the ID of a playlist in the listing of the user's playlists, which may name it
// in its link alone, or with the VL prefix of its browse page.
//
// Returns:
//   - string: the playlist ID, such as PL… or LM.
//   - bool: whether the entry is a playlist.
func (e *entry) feedID() (string, bool) {
	if e.IEKey != "" && e.IEKey != extractorTab {
		return "", false
	}

	id := e.ID

	parsed, err := url.Parse(e.URL)
	if err == nil && parsed.Query().Get("list") != "" {
		id = parsed.Query().Get("list")
	}

	if len(id) > len(browsePrefix) {
		id = strings.TrimPrefix(id, browsePrefix)
	}

	return id, links.PlaylistID.MatchString(id) && !links.VideoID.MatchString(id)
}

// accountTitle names one of the playlists YouTube keeps for every signed-in account.
//
// Parameters:
//   - id: the playlist's ref.
//
// Returns:
//   - string: such as Liked Music or Watch later, or id itself for any other playlist.
func accountTitle(id string) string {
	switch id {
	case links.LikedMusic:
		return likedMusicTitle
	case links.LikedVideos:
		return likedVideosTitle
	case links.WatchLater:
		return watchLaterTitle
	case links.History:
		return historyTitle
	default:
		return id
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
