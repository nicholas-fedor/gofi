// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
)

// jellyfinServer is a Jellyfin server, seen as one user.
type jellyfinServer struct {
	// client calls the server.
	client *jellyfin.Client
	// userID is the user whose library is synced and played.
	userID string
}

// Jellyfin source details.
const (
	// FieldJellyfinToken is the credential field holding the access token.
	FieldJellyfinToken = "token"
	// ExtraJellyfinUser is the extra detail holding the user's ID.
	ExtraJellyfinUser = "userId"
	// ExtraJellyfinDevice is the extra detail holding gofi's device ID on the server.
	ExtraJellyfinDevice = "deviceId"
)

// ErrMissingDetails is returned for a source whose stored details are incomplete.
var ErrMissingDetails = errors.New("source details are missing (remove and add the source again)")

var _ Server = (*jellyfinServer)(nil)

// newJellyfinServer builds a Jellyfin server from an account's token and details.
//
// Parameters:
//   - acct: the account.
//   - fields: the stored credential fields.
//   - client: the HTTP client.
//
// Returns:
//   - *jellyfinServer: the server.
//   - error: [ErrMissingDetails], or a bad URL.
func newJellyfinServer(
	acct *accounts.Account, fields map[string]secrets.Secret, client *http.Client,
) (*jellyfinServer, error) {
	token := fields[FieldJellyfinToken]
	userID, deviceID := acct.Extra[ExtraJellyfinUser], acct.Extra[ExtraJellyfinDevice]

	if token.Empty() || userID == "" || deviceID == "" {
		return nil, fmt.Errorf("%s: %w", acct.Name, ErrMissingDetails)
	}

	jf, err := jellyfin.New(acct.URL, deviceID, token, client)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", acct.Name, err)
	}

	return &jellyfinServer{client: jf, userID: userID}, nil
}

// Describe checks the server and the token.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//
// Returns:
//   - string: "jellyfin".
//   - error: the call failure, such as a revoked token.
func (s *jellyfinServer) Describe(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	_, err := s.client.Info(ctx)
	if err != nil {
		return "", err //nolint:wrapcheck // The caller names the source.
	}

	return KindJellyfin, nil
}

// Page returns one page of the user's songs.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - offset: how many songs to skip.
//   - size: the page size.
//
// Returns:
//   - []library.Track: the songs as tracks.
//   - error: the request failure.
func (s *jellyfinServer) Page(ctx context.Context, offset, size int) ([]library.Track, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	songs, err := s.client.Songs(ctx, s.userID, offset, size)
	if err != nil {
		return nil, err //nolint:wrapcheck // The caller names the source.
	}

	tracks := make([]library.Track, 0, len(songs))
	for i := range songs {
		tracks = append(tracks, jellyfinTrack(&songs[i]))
	}

	return tracks, nil
}

// Paging returns the default paging, since the server answers page requests in parallel.
//
// Returns:
//   - Paging: the paging.
func (s *jellyfinServer) Paging() Paging {
	return Paging{Size: pageSize, Workers: workers}
}

// Scan reports nothing: Jellyfin offers no scan time to ordinary users, so every sync fetches
// the whole library and writes only what changed.
//
// Parameters:
//   - _: unused.
//
// Returns:
//   - ScanState: always empty.
//   - error: always nil.
func (s *jellyfinServer) Scan(_ context.Context) (ScanState, error) {
	return ScanState{LastScan: "", Scanning: false}, nil
}

// Source returns the playback source.
//
// Returns:
//   - sources.Source: the source.
func (s *jellyfinServer) Source() sources.Source { //nolint:ireturn // The Server interface returns it.
	return jellyfin.NewSource(s.client, s.userID)
}

// jellyfinTrack turns an audio item into a library track.
//
// Parameters:
//   - song: the item.
//
// Returns:
//   - library.Track: the track, without the source fields that SyncSource sets.
func jellyfinTrack(song *jellyfin.Song) library.Track {
	artist := strings.Join(song.Artists, ", ")
	if artist == "" {
		artist = song.AlbumArtist
	}

	genre := ""
	if len(song.Genres) > 0 {
		genre = song.Genres[0]
	}

	return library.Track{
		ModTime:     song.Added(),
		Path:        "",
		Root:        "",
		Ref:         song.ID,
		Title:       song.Name,
		Artist:      artist,
		Album:       song.Album,
		AlbumArtist: song.AlbumArtist,
		Genre:       genre,
		Codec:       audio.CodecForName("." + song.Container).String(),
		ID:          0,
		SourceID:    0,
		Size:        0,
		Duration:    song.Length(),
		TrackNo:     song.IndexNumber,
		DiscNo:      song.ParentIndexNumber,
		Year:        song.ProductionYear,
	}
}
