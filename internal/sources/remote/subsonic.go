// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"fmt"
	"net/http"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
)

// subsonicServer is a Subsonic-compatible server, such as Navidrome.
type subsonicServer struct {
	// client calls the server.
	client *subsonic.Client
}

var _ Server = (*subsonicServer)(nil)

// newSubsonicServer builds a Subsonic server from an account's credential fields.
//
// Parameters:
//   - acct: the account.
//   - fields: the stored credential fields.
//   - client: the HTTP client.
//
// Returns:
//   - *subsonicServer: the server.
//   - error: missing credentials or a bad URL.
func newSubsonicServer(
	acct *accounts.Account, fields map[string]secrets.Secret, client *http.Client,
) (*subsonicServer, error) {
	auth, err := subsonic.AuthFromFields(acct.User, fields)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", acct.Name, err)
	}

	sub, err := subsonic.New(acct.URL, auth, client)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", acct.Name, err)
	}

	return &subsonicServer{client: sub}, nil
}

// Describe pings the server.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//
// Returns:
//   - string: the server software, such as navidrome, or "".
//   - error: the ping failure.
func (s *subsonicServer) Describe(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	server, err := s.client.Ping(ctx)
	if err != nil {
		return "", err //nolint:wrapcheck // The caller names the source.
	}

	return server.Type, nil
}

// Page returns one page of songs.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - offset: how many songs to skip.
//   - size: the page size.
//
// Returns:
//   - []library.Track: the songs as tracks.
//   - error: the request failure.
func (s *subsonicServer) Page(ctx context.Context, offset, size int) ([]library.Track, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	songs, err := s.client.Songs(ctx, offset, size)
	if err != nil {
		return nil, err //nolint:wrapcheck // The caller names the source.
	}

	tracks := make([]library.Track, 0, len(songs))
	for i := range songs {
		tracks = append(tracks, subsonicTrack(&songs[i]))
	}

	return tracks, nil
}

// Paging returns the default paging, since the server answers page requests in parallel.
//
// Returns:
//   - Paging: the paging.
func (s *subsonicServer) Paging() Paging {
	return Paging{Size: pageSize, Workers: workers}
}

// Scan reports the server's library scan. Servers without getScanStatus report nothing, which
// only costs the up-to-date shortcut.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//
// Returns:
//   - ScanState: the scan state, empty when the server cannot say.
//   - error: always nil.
func (s *subsonicServer) Scan(ctx context.Context) (ScanState, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	scan, err := s.client.Scan(ctx)
	if err != nil {
		return ScanState{}, nil
	}

	return ScanState{LastScan: scan.LastScan, Scanning: scan.Scanning}, nil
}

// Source returns the playback source.
//
// Returns:
//   - sources.Source: the source.
func (s *subsonicServer) Source() sources.Source { //nolint:ireturn // The Server interface returns it.
	return subsonic.NewSource(s.client)
}

// subsonicTrack turns a song into a library track.
//
// Parameters:
//   - song: the song.
//
// Returns:
//   - library.Track: the track, without the source fields that SyncSource sets.
func subsonicTrack(song *subsonic.Song) library.Track {
	return library.Track{
		ModTime:     song.Added(),
		Path:        "",
		Root:        "",
		Ref:         song.ID,
		Title:       song.Title,
		Artist:      song.Artist,
		Album:       song.Album,
		AlbumArtist: song.DisplayAlbumArtist,
		Genre:       song.Genre,
		Codec:       audio.CodecForName("." + song.Suffix).String(),
		ID:          0,
		SourceID:    0,
		Size:        song.Size,
		Duration:    song.Length(),
		TrackNo:     song.Track,
		DiscNo:      song.DiscNumber,
		Year:        song.Year,
	}
}
