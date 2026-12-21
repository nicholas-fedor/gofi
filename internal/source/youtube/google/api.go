// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package google

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// Channel is the YouTube channel of the signed-in account.
type Channel struct {
	// Title is the channel's name, or "" for an account without a channel.
	Title string
	// Likes is the ID of the playlist of the videos the account liked, LL, or "" for an account
	// without a channel.
	Likes string
}

// Thumbnail is one of the images the YouTube Data API names for a playlist or a video.
type Thumbnail struct {
	// URL is the image.
	URL string
	// Width is its width, or 0 when unknown.
	Width int
	// Height is its height, or 0 when unknown.
	Height int
}

// Playlist is a playlist as the YouTube Data API lists it.
type Playlist struct {
	// ID is the playlist ID.
	ID string
	// Title is its name.
	Title string
	// Owner is the channel that made it.
	Owner string
	// Thumbnails are its images, the largest last.
	Thumbnails []Thumbnail
	// Count is how many videos it holds.
	Count int
}

// PlaylistPage is one page of the account's playlists.
type PlaylistPage struct {
	// Next is the token of the next page, or "" for the last.
	Next string
	// Items are the playlists.
	Items []Playlist
}

// Data API paging.
const (
	// PageSize is the most items one page of the Data API holds.
	PageSize = 50
	// listParts are the parts of playlists and their items that gofi requests.
	listParts = "snippet,contentDetails"
	// partParam is the query parameter that lists the parts of a resource a call requests.
	partParam = "part"
)

// Channel reads the name of the account's channel and its liked videos playlist.
//
// Parameters:
//   - ctx: bounds the calls.
//
// Returns:
//   - Channel: the channel, or empty for an account without one.
//   - error: as the calls fail, such as [ErrSignedOut] or an error matching
//     [signin.ErrAPIDisabled].
func (s *Session) Channel(ctx context.Context) (Channel, error) {
	var answer channelList

	err := s.get(ctx, "channels", url.Values{partParam: {listParts}, "mine": {"true"}}, &answer)
	if err != nil {
		return Channel{}, fmt.Errorf("read the YouTube channel: %w", err)
	}

	if len(answer.Items) == 0 {
		return Channel{Title: "", Likes: ""}, nil
	}

	first := answer.Items[0]

	return Channel{
		Title: strings.TrimSpace(first.Snippet.Title), Likes: first.ContentDetails.RelatedPlaylists.Likes,
	}, nil
}

// Playlists reads one page of the playlists the account made or saved by up to [PageSize] at a
// time.
//
// An account without a YouTube channel has none, so its page is empty.
//
// Parameters:
//   - ctx: bounds the calls.
//   - token: the token of the page, or "" for the first.
//
// Returns:
//   - PlaylistPage: the page.
//   - error: as the calls fail.
func (s *Session) Playlists(ctx context.Context, token string) (PlaylistPage, error) {
	query := url.Values{partParam: {listParts}, "mine": {"true"}, "maxResults": {strconv.Itoa(PageSize)}}
	if token != "" {
		query.Set("pageToken", token)
	}

	var answer playlistList

	err := s.get(ctx, "playlists", query, &answer)
	if errors.Is(err, errNoChannel) {
		return PlaylistPage{Next: "", Items: nil}, nil
	}

	if err != nil {
		return PlaylistPage{}, fmt.Errorf("list the YouTube playlists: %w", err)
	}

	return PlaylistPage{Next: answer.NextPageToken, Items: answer.playlists()}, nil
}

// PlaylistsByID reads the playlists with the IDs given, such as LM and LL, which the account's own
// listing leaves out. A playlist the API does not have is left out.
//
// Parameters:
//   - ctx: bounds the call.
//   - ids: the playlist IDs, at most [PageSize].
//
// Returns:
//   - []Playlist: the playlists the API has, in the order it gives them.
//   - error: as the call fails.
func (s *Session) PlaylistsByID(ctx context.Context, ids ...string) ([]Playlist, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	query := url.Values{
		partParam: {listParts}, "id": {strings.Join(ids, ",")}, "maxResults": {strconv.Itoa(PageSize)},
	}

	var answer playlistList

	err := s.get(ctx, "playlists", query, &answer)
	if err != nil {
		return nil, fmt.Errorf("read the YouTube playlists %s: %w", strings.Join(ids, ", "), err)
	}

	return answer.playlists(), nil
}

// playlists returns the playlists of an answer.
//
// Returns:
//   - []Playlist: the playlists, in order.
func (l *playlistList) playlists() []Playlist {
	found := make([]Playlist, 0, len(l.Items))

	for i := range l.Items {
		item := &l.Items[i]

		found = append(found, Playlist{
			ID: item.ID, Title: item.Snippet.Title, Owner: item.Snippet.ChannelTitle,
			Thumbnails: item.Snippet.Thumbnails.sorted(), Count: item.ContentDetails.ItemCount,
		})
	}

	return found
}

// sorted returns the images, the smallest first and the largest last.
//
// Returns:
//   - []Thumbnail: the images.
func (t thumbnailSet) sorted() []Thumbnail {
	found := make([]Thumbnail, 0, len(t))

	for _, size := range slices.Sorted(maps.Keys(t)) {
		picture := t[size]
		if picture.URL != "" {
			found = append(found, Thumbnail(picture))
		}
	}

	slices.SortStableFunc(found, func(a, b Thumbnail) int { return cmp.Compare(a.Width, b.Width) })

	return found
}
