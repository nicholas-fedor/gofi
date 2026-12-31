// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/auth"
)

// listing is one reading of the account and its playlists.
type listing struct {
	// user is the account's username.
	user string
	// pinned are Likes and Reposts, which come first in every order.
	pinned []catalog.Playlist
	// own are the account's playlists, in the API's order.
	own []catalog.DatedPlaylist
}

// The refs of the playlists SoundCloud keeps for the account, and how they are read.
const (
	// likesRef is the ref of the account's liked tracks.
	likesRef = "likes"
	// repostsRef is the ref of the account's reposted tracks.
	repostsRef = "reposts"
	// likesTitle is what the Playlists view calls the liked tracks.
	likesTitle = "Likes"
	// repostsTitle is what the Playlists view calls the reposted tracks.
	repostsTitle = "Reposts"
	// maxTracks is the most tracks one playlist lists.
	maxTracks = maxPages * pageLimit
	// everyAccess is the access value that requests every track of a listing, whatever the
	// account's access. The tracks SoundCloud serves as a preview, or blocks, are listed with their
	// availability.
	everyAccess = "playable,preview,blocked"
)

// PlaylistTracks returns a playlist's tracks in order. The playlist is the account's likes, its
// reposts, one of its playlists, or one a search found. It returns every track whatever the
// account's access, and remembers each track's [catalog.Availability].
//
// Parameters:
//   - ctx: bounds the calls.
//   - ref: likes for the liked tracks, reposts for the reposted ones, or a playlist's URN.
//
// Returns:
//   - []catalog.Track: the tracks, at most 5,000.
//   - error: an error for a ref that is no playlist, or as the API calls return.
func (s *service) PlaylistTracks(ctx context.Context, ref string) ([]catalog.Track, error) {
	query := listQuery(pageLimit, "access", everyAccess)

	var segments []string

	switch {
	case ref == likesRef:
		segments = []string{"me", "likes", "tracks"}
	case ref == repostsRef:
		segments = []string{"me", "reposts", "tracks"}
	case playlistURN.MatchString(ref):
		segments = []string{"playlists", ref, "tracks"}
	default:
		return nil, fmt.Errorf("%w: %q", errBadRef, ref)
	}

	asked := time.Now()

	items, err := collect[track](ctx, s.api, s.api.path(query, segments...), maxTracks)
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", ref, err)
	}

	return s.tracksOf(items, asked), nil
}

// Playlists returns one page of what the Playlists view lists for the account. Likes and Reposts
// come first, and then the account's own playlists in the query's order.
//
// The API's "/me/playlists" takes no order. gofi sorts the playlists from the whole listing by
// their created_at, title, last_modified, and track_count.
//
// Parameters:
//   - ctx: bounds the calls.
//   - query: the page and its order, one of the four the account's playlists list in.
//
// Returns:
//   - catalog.Page[catalog.Playlist]: the playlists, with the listing's full count.
//   - error: [catalog.ErrBadListQuery] or [catalog.ErrUnsupportedSort] before any call, or as the
//     API calls return.
func (s *service) Playlists(ctx context.Context, query catalog.PlaylistQuery) (catalog.Page[catalog.Playlist], error) {
	err := catalog.CheckPlaylistQuery(query, playlistSorts())
	if err != nil {
		return catalog.Page[catalog.Playlist]{}, err
	}

	found, err := s.lists.Load(ctx, s.listing)
	if err != nil {
		return catalog.Page[catalog.Playlist]{}, err //nolint:wrapcheck // The listing's failure says what failed.
	}

	own, err := catalog.SortPlaylists(found.own, query)
	if err != nil {
		return catalog.Page[catalog.Playlist]{}, err
	}

	all := slices.Concat(found.pinned, own)

	return catalog.Page[catalog.Playlist]{
		Items: catalog.PageItems(all, query.Offset, query.Limit), Total: len(all), Skipped: 0,
	}, nil
}

// listing reads the account and its playlists at once.
//
// Parameters:
//   - ctx: bounds the calls.
//
// Returns:
//   - listing: the username and the playlists.
//   - error: as the API calls return.
func (s *service) listing(ctx context.Context) (listing, error) {
	var (
		me             account
		sent           []playlist
		meErr, listErr error
		wg             sync.WaitGroup
	)

	asked := time.Now()

	wg.Go(func() { meErr = s.api.get(ctx, s.api.path(nil, "me"), &me) })
	wg.Go(func() {
		first := s.api.path(listQuery(pageLimit, "show_tracks", "false"), "me", "playlists")

		sent, listErr = collect[playlist](ctx, s.api, first, maxTracks)
	})
	wg.Wait()

	if meErr != nil {
		return listing{}, fmt.Errorf("read the SoundCloud account: %w", meErr)
	}

	if listErr != nil {
		return listing{}, fmt.Errorf("list the SoundCloud playlists: %w", listErr)
	}

	likes := me.LikesCount
	if likes == 0 {
		likes = me.PublicFavoritesCount
	}

	pinned := []catalog.Playlist{
		{
			Source: s.key, Ref: likesRef, Title: likesTitle, Owner: me.Username, Count: likes, Duration: 0,
			Smart: false, ReadOnly: false,
		},
		// The account's count of reposts includes its reposted playlists too, so the number of
		// reposted tracks is unknown.
		{
			Source: s.key, Ref: repostsRef, Title: repostsTitle, Owner: me.Username, Count: 0, Duration: 0,
			Smart: false, ReadOnly: false,
		},
	}

	own := make([]catalog.DatedPlaylist, 0, len(sent))

	for i := range sent {
		if playlistURN.MatchString(sent[i].URN) {
			own = append(own, s.datedPlaylistOf(&sent[i], asked))
		}
	}

	return listing{user: me.Username, pinned: pinned, own: own}, nil
}

// collect reads every page of a listing and follows each page's next address on the API's host, up
// to most entries or 25 pages.
//
// Parameters:
//   - ctx: bounds the calls.
//   - reader: the API.
//   - first: the first page's address, which asks for linked_partitioning.
//   - most: the most entries to read.
//
// Returns:
//   - []T: the entries, in order.
//   - error: an error for a link off the API's host, [auth.ErrSignedOut] wrapped with
//     [source.ErrSignIn], [auth.ErrRateLimited], a not-found error, an error with the status and
//     SoundCloud's message for any other error answer, [auth.ErrBadResponse], or the request
//     failure with its URL redacted.
func collect[T any](ctx context.Context, reader *api, first *url.URL, most int) ([]T, error) {
	var all []T

	target := first

	for range maxPages {
		var next page[T]

		err := reader.get(ctx, target, &next)
		if err != nil {
			return nil, err
		}

		all = append(all, next.Collection...)

		if next.NextHref == "" || len(all) >= most {
			break
		}

		target, err = url.Parse(next.NextHref)
		if err != nil {
			return nil, fmt.Errorf("%w: a next page's address does not parse", auth.ErrBadResponse)
		}
	}

	return all[:min(len(all), most)], nil
}

// playlistSorts returns the orders of a SoundCloud account's playlists in menu order. The default
// is the newest first. By title, the latest change first, and the most tracks first follow it.
//
// Returns:
//   - []catalog.PlaylistSort: the orders, in a new slice.
func playlistSorts() []catalog.PlaylistSort {
	return []catalog.PlaylistSort{
		catalog.PlaylistAdded, catalog.PlaylistName, catalog.PlaylistChanged, catalog.PlaylistTracks,
	}
}
