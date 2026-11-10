// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"context"
	"fmt"
	"net/url"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// listing remembers the last listing of the account's playlists, so the pages after the first
// come from the same listing.
type listing struct {
	// at is when the listing was read, or the zero time before the first.
	at time.Time
	// playlists are Likes, Reposts, then the account's playlists.
	playlists []catalog.Playlist
	// mu guards the fields above.
	mu sync.Mutex
}

// The refs of the playlists SoundCloud keeps for the account, and how they are read.
const (
	// LikesRef is the ref of the account's liked tracks.
	LikesRef = "likes"
	// RepostsRef is the ref of the account's reposted tracks.
	RepostsRef = "reposts"
	// likesTitle is what the Playlists view calls the liked tracks.
	likesTitle = "Likes"
	// repostsTitle is what the Playlists view calls the reposted tracks.
	repostsTitle = "Reposts"
	// keptLists is how many playlists SoundCloud keeps for every account: Likes and Reposts.
	keptLists = 2
	// maxTracks is the most tracks one playlist lists.
	maxTracks = maxPages * pageLimit
	// listingTTL is how long a listing serves the pages after its first.
	listingTTL = time.Minute
	// everyAccess asks a listing for every track whatever the account's access, so the tracks
	// SoundCloud serves as a preview, or blocks, are listed with their availability.
	everyAccess = "playable,preview,blocked"
)

// PlaylistTracks returns a playlist's tracks in order. The playlist is the account's likes, its
// reposts, one of its playlists or one a search found. It returns every track whatever the
// account's access, and remembers each track's [catalog.Availability].
//
// Parameters:
//   - ctx: bounds the calls.
//   - ref: [LikesRef], [RepostsRef], or a playlist's URN.
//
// Returns:
//   - []catalog.Track: the tracks, at most 5,000.
//   - error: [ErrBadRef], or as the API calls return.
func (s *Source) PlaylistTracks(ctx context.Context, ref string) ([]catalog.Track, error) {
	query := listQuery(pageLimit, "access", everyAccess)

	var segments []string

	switch {
	case ref == LikesRef:
		segments = []string{"me", "likes", "tracks"}
	case ref == RepostsRef:
		segments = []string{"me", "reposts", "tracks"}
	case playlistURN.MatchString(ref):
		segments = []string{"playlists", ref, "tracks"}
	default:
		return nil, fmt.Errorf("%w: %q", ErrBadRef, ref)
	}

	items, err := collect[track](ctx, s.api, s.api.path(query, segments...), maxTracks)
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", ref, err)
	}

	return s.tracksOf(items), nil
}

// Playlists returns one page of the playlists the Playlists view lists for the account: Likes,
// Reposts, then the account's own playlists. The first page reads the listing again, and the
// pages after it come from that listing while it is fresh.
//
// Parameters:
//   - ctx: bounds the calls.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Playlist]: the playlists, with the listing's full count.
//   - error: [catalog.ErrBadListQuery], or as the API calls return.
func (s *Source) Playlists(ctx context.Context, query catalog.ListQuery) (catalog.Page[catalog.Playlist], error) {
	if query.Offset < 0 || query.Limit < 1 {
		return catalog.Page[catalog.Playlist]{}, fmt.Errorf("%w: offset %d, limit %d", catalog.ErrBadListQuery,
			query.Offset, query.Limit)
	}

	all, ok := s.lists.fresh()
	if query.Offset == 0 || !ok {
		var err error

		all, _, err = s.listing(ctx)
		if err != nil {
			return catalog.Page[catalog.Playlist]{}, err
		}
	}

	from := min(query.Offset, len(all))
	to := min(from+query.Limit, len(all))

	return catalog.Page[catalog.Playlist]{Items: append([]catalog.Playlist(nil), all[from:to]...), Total: len(all)}, nil
}

// listing reads the account and its playlists, and remembers them.
//
// Parameters:
//   - ctx: bounds the calls.
//
// Returns:
//   - []catalog.Playlist: Likes, Reposts, then the account's playlists.
//   - account: the account.
//   - error: as the API calls return.
func (s *Source) listing(ctx context.Context) ([]catalog.Playlist, account, error) {
	var me account

	err := s.api.get(ctx, s.api.path(nil, "me"), &me)
	if err != nil {
		return nil, account{}, fmt.Errorf("read the SoundCloud account: %w", err)
	}

	own, err := collect[playlist](ctx, s.api, s.api.path(listQuery(pageLimit, "show_tracks", "false"), "me",
		"playlists"), maxTracks)
	if err != nil {
		return nil, account{}, fmt.Errorf("list the SoundCloud playlists: %w", err)
	}

	likes := me.LikesCount
	if likes == 0 {
		likes = me.PublicFavoritesCount
	}

	all := make([]catalog.Playlist, 0, len(own)+keptLists)

	all = append(all,
		catalog.Playlist{
			Source: s.key, Ref: LikesRef, Title: likesTitle, Owner: me.Username, Count: likes, Duration: 0,
		},
		// The account's reposts count its reposted playlists too, so the tracks' count stays unknown.
		catalog.Playlist{
			Source: s.key, Ref: RepostsRef, Title: repostsTitle, Owner: me.Username, Count: 0, Duration: 0,
		},
	)

	for i := range own {
		if playlistURN.MatchString(own[i].URN) {
			all = append(all, s.playlistOf(&own[i]))
		}
	}

	s.lists.keep(all)

	return all, me, nil
}

// newListing returns a listing nothing has read yet.
//
// Returns:
//   - *listing: the listing.
func newListing() *listing {
	return &listing{at: time.Time{}, playlists: nil, mu: sync.Mutex{}}
}

// fresh returns the last listing while it is fresh.
//
// Returns:
//   - []catalog.Playlist: the playlists.
//   - bool: whether a listing was read within the last minute.
func (l *listing) fresh() ([]catalog.Playlist, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.at.IsZero() || time.Since(l.at) > listingTTL {
		return nil, false
	}

	return l.playlists, true
}

// keep remembers a listing.
//
// Parameters:
//   - playlists: the playlists.
func (l *listing) keep(playlists []catalog.Playlist) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.at, l.playlists = time.Now(), playlists
}

// collect reads every page of a listing and follows each page's next address on the API's host.
// It reads up to most entries or 25 pages.
//
// Parameters:
//   - ctx: bounds the calls.
//   - reader: the API.
//   - first: the first page's address, which asks for linked_partitioning.
//   - most: the most entries to read.
//
// Returns:
//   - []T: the entries, in order.
//   - error: [ErrForeignLink], [ErrSignedOut] wrapped with [source.ErrSignIn],
//     [soundcloudkind.ErrRateLimited], [ErrNotFound], an [*APIError], [ErrBadResponse], or the
//     request failure with its URL redacted.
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
			return nil, fmt.Errorf("%w: a next page's address does not parse", ErrBadResponse)
		}
	}

	return all[:min(len(all), most)], nil
}
