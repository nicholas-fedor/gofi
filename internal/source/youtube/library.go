// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts/cache"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/google"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// library is one listing of the account's playlists, with how each one is read.
type library struct {
	// api has the ref of each playlist whose videos the Data API reads.
	api map[string]bool
	// channel is the channel name the listing of a Google account read, or "".
	channel string
	// playlists are the playlists, in YouTube's order.
	playlists []catalog.Playlist
}

// libraryLimit is the most playlists, and the most videos of a playlist, a listing reads.
const libraryLimit = 1000

// hiddenTitles are the titles the Data API gives a video of a playlist that no one can play.
var hiddenTitles = []string{"Private video", "Deleted video"}

// Playlists returns one page of the playlists of the account.
//
// Liked Music and Liked Videos come first. With browser cookies, Watch later and History come next.
// Then come the playlists the user made or saved, in the query's order.
//
// YouTube's own order is the one it lists them in, and gofi sorts them for the others. A source with
// no account lists none.
//
// Parameters:
//   - ctx: bounds the run or the calls.
//   - query: the page and its order. YouTube's own order and by title always list, and a Google
//     account's also by the most videos.
//
// Returns:
//   - catalog.Page[catalog.Playlist]: the playlists, with the listing's full count.
//   - error: [catalog.ErrBadListQuery] or [catalog.ErrUnsupportedSort] before the listing is read,
//     or the listing's failure, which matches [source.ErrSignIn] when signing in again fixes it.
func (s *service) Playlists(ctx context.Context, query catalog.PlaylistQuery) (catalog.Page[catalog.Playlist], error) {
	err := catalog.CheckPlaylistQuery(query, s.playlistSorts())
	if err != nil {
		return catalog.Page[catalog.Playlist]{}, err
	}

	if s.login.Anonymous() {
		return catalog.Page[catalog.Playlist]{Items: nil, Total: 0, Skipped: 0}, nil
	}

	listed, err := s.library.Load(ctx, s.listing)
	if err != nil {
		return catalog.Page[catalog.Playlist]{}, err //nolint:wrapcheck // The listing's failure says what failed.
	}

	all, err := ordered(listed.playlists, &query)
	if err != nil {
		return catalog.Page[catalog.Playlist]{}, err
	}

	from := min(query.Offset, len(all))
	to := min(from+query.Limit, len(all))

	return catalog.Page[catalog.Playlist]{Items: slices.Clone(all[from:to]), Total: len(all), Skipped: 0}, nil
}

// PlaylistTracks lists the videos of a playlist, a mix, a YouTube Music album, or the watch
// history, up to its first thousand.
//
// The playlists a Google account's listing read through the Data API are read through it. The rest
// are read from YouTube itself, or through yt-dlp with the browser cookies the source reads. A source
// with both reads Liked Music through the cookies when the API did not list it, or when the API
// fails to read it.
//
// Parameters:
//   - ctx: bounds the run or the calls.
//   - playlist: the playlist ID, or [links.History].
//
// Returns:
//   - []catalog.Track: the playable videos, in playlist order.
//   - error: an error for a bad ref, or the listing's failure, which matches [source.ErrSignIn]
//     when signing in again fixes it.
func (s *service) PlaylistTracks(ctx context.Context, playlist string) ([]catalog.Track, error) {
	viaAPI := s.viaAPI(playlist)

	// A later listing may change the way the playlist is read.
	cache.While(ctx, func() bool { return s.viaAPI(playlist) == viaAPI })

	if !viaAPI {
		return s.feedTracks(ctx, playlist)
	}

	tracks, err := s.googleTracks(ctx, playlist)
	if err != nil && playlist == links.LikedMusic && s.login.Cookies != nil {
		return s.feedTracks(ctx, playlist)
	}

	return tracks, err
}

// feedTracks lists the videos of a playlist from YouTube itself or through yt-dlp, up to its first
// thousand, or a mix's first 50.
//
// Parameters:
//   - ctx: bounds the requests and the run.
//   - playlist: the playlist ID, or [links.History].
//
// Returns:
//   - []catalog.Track: the playable videos, in playlist order.
//   - error: an error for a bad ref, or the run's failure.
func (s *service) feedTracks(ctx context.Context, playlist string) ([]catalog.Track, error) {
	page, err := links.PlaylistPage(playlist)
	if err != nil {
		return nil, err
	}

	listing, err := s.read(ctx, s.askPlaylist(playlist, "", libraryLimit),
		func(args ytdlp.Args) []string { return args.Playlist(page) })
	if err != nil {
		return nil, fmt.Errorf("list playlist %s: %w", playlist, err)
	}

	return listing.tracks(s.key, s.locked()), nil
}

// listing reads the account's whole listing of playlists.
//
// Parameters:
//   - ctx: bounds the run or the calls.
//
// Returns:
//   - library: the listing, which is empty for an anonymous viewer. The caller does not change it.
//   - error: the listing's failure, which matches [source.ErrSignIn] when signing in again fixes
//     it.
func (s *service) listing(ctx context.Context) (library, error) {
	var (
		listed library
		err    error
	)

	switch {
	case s.session != nil:
		listed, err = s.googleListing(ctx)
	case s.login.Cookies != nil:
		listed.playlists, err = s.feedPlaylists(ctx)
	default:
	}

	if err != nil {
		return library{}, source.MarkSignIn(err, google.ErrSignedOut)
	}

	return listed, nil
}

// playlistSorts returns the orders the account's playlists list in, the default first.
//
// The orders are YouTube's own, which is the default, and by title. A Google account's list by the
// most videos too, from each playlist's contentDetails.itemCount. gofi sorts them itself, since the
// Data API's playlists.list takes no order. Its snippet.publishedAt is when a playlist was created
// and not when the user saved it, so no order reads it. See
// https://developers.google.com/youtube/v3/docs/playlists.
//
// Returns:
//   - []catalog.PlaylistSort: the orders, in a new slice.
func (s *service) playlistSorts() []catalog.PlaylistSort {
	if s.session == nil {
		return []catalog.PlaylistSort{catalog.PlaylistSourceOrder, catalog.PlaylistName}
	}

	return []catalog.PlaylistSort{catalog.PlaylistSourceOrder, catalog.PlaylistName, catalog.PlaylistTracks}
}

// viaAPI reports whether a playlist's videos come through the Data API.
//
// They do for a playlist the last listing read through it, and for a Google account's liked
// playlists before any listing. A source that also reads browser cookies reads the playlists the
// listing added through them with yt-dlp. Those are Watch later and History, and Liked Music when
// the API did not list it.
//
// Parameters:
//   - playlist: the playlist ID.
//
// Returns:
//   - bool: whether the Data API reads it.
func (s *service) viaAPI(playlist string) bool {
	listed := s.library.Last()

	switch {
	case s.session == nil:
		return false
	case listed.api[playlist]:
		return true
	case playlist == links.LikedMusic || playlist == links.LikedVideos:
		return !listed.byCookies(playlist)
	default:
		return false
	}
}

// withCookieLists adds to a Google account's listing the playlists only browser cookies reach.
//
// Liked Music, when the API did not list it, goes ahead of Liked Videos. Watch later and History
// follow the liked playlists, and the playlists the user made come last. An added playlist costs a
// run of yt-dlp only when it is opened, and the listing is as fast as the API's.
//
// Parameters:
//   - found: the playlists the Data API listed, the liked ones first.
//   - owner: the account's channel name, or "".
//
// Returns:
//   - []catalog.Playlist: the listing, in a new slice.
func (s *service) withCookieLists(found []catalog.Playlist, owner string) []catalog.Playlist {
	liked := 0
	for liked < len(found) && (found[liked].Ref == links.LikedMusic || found[liked].Ref == links.LikedVideos) {
		liked++
	}

	head := slices.Clone(found[:liked])
	if !slices.ContainsFunc(head, func(one catalog.Playlist) bool { return one.Ref == links.LikedMusic }) {
		head = slices.Insert(head, 0, s.accountPlaylist(links.LikedMusic, owner))
	}

	feeds := []catalog.Playlist{s.accountPlaylist(links.WatchLater, owner), s.accountPlaylist(links.History, owner)}

	return slices.Concat(head, feeds, found[liked:])
}

// byCookies reports whether the listing has a playlist that it did not read through the Data API, whose
// videos browser cookies then read.
//
// Parameters:
//   - ref: the playlist ID.
//
// Returns:
//   - bool: whether the listing has it from outside the API.
func (l library) byCookies(ref string) bool {
	return !l.api[ref] && slices.ContainsFunc(l.playlists, func(one catalog.Playlist) bool { return one.Ref == ref })
}

// ordered returns a listing of the account's playlists in an order.
//
// Liked Music, Liked Videos, Watch later, and History come first in YouTube's order, whichever way
// the order runs, since YouTube keeps them for every account. The rest follow in the order.
//
// Parameters:
//   - listing: the listing, in YouTube's order, which ordered does not change.
//   - query: the order and whether it runs the other way, without its page being read.
//
// Returns:
//   - []catalog.Playlist: the playlists, in a new slice.
//   - error: [catalog.ErrUnsupportedSort] for a value that is not an order.
func ordered(listing []catalog.Playlist, query *catalog.PlaylistQuery) ([]catalog.Playlist, error) {
	pinned := make([]catalog.Playlist, 0, len(listing))
	rest := make([]catalog.DatedPlaylist, 0, len(listing))

	for i := range listing {
		// Only the playlists YouTube keeps for every account have a title of their own.
		if accountTitle(listing[i].Ref) != listing[i].Ref {
			pinned = append(pinned, listing[i])

			continue
		}

		rest = append(rest, catalog.DatedPlaylist{Created: time.Time{}, Changed: time.Time{}, Playlist: listing[i]})
	}

	sorted, err := catalog.SortPlaylists(rest, *query)
	if err != nil {
		return nil, err
	}

	return slices.Concat(pinned, sorted), nil
}
