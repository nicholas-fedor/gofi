// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Registrar receives playback sources by key.
type Registrar interface {
	Register(name string, src sources.Source)
}

// KindSubsonic names Subsonic-compatible sources, such as Navidrome.
const KindSubsonic = "subsonic"

// pageSize is how many songs one sync request asks for.
const pageSize = 500

// ErrUnknownKind is returned for a source kind gofi cannot connect to.
var ErrUnknownKind = errors.New("unknown source kind")

// Key names an account's songs in queue items and the interface, such as "navidrome:3".
//
// Parameters:
//   - acct: the account.
//
// Returns:
//   - string: the key.
func Key(acct *accounts.Account) string {
	label := acct.Server
	if label == "" {
		label = acct.Kind
	}

	return library.SourceKey(label, acct.ID)
}

// Connect builds the playback source of an account from its stored credentials.
//
// Parameters:
//   - ctx: bounds reading the credentials.
//   - creds: the secrets store.
//   - acct: the account.
//   - client: the HTTP client.
//
// Returns:
//   - sources.Source: the playback source.
//   - error: [ErrUnknownKind], or the credentials failure.
func Connect( //nolint:ireturn // Each kind has its own source type.
	ctx context.Context, creds secrets.Store, acct *accounts.Account, client *http.Client,
) (sources.Source, error) {
	sub, err := subsonicClient(ctx, creds, acct, client)
	if err != nil {
		return nil, err
	}

	return subsonic.NewSource(sub), nil
}

// Register adds the playback source of every account to registrar. An account that cannot be
// connected is skipped and reported, and the others still register.
//
// Parameters:
//   - ctx: bounds the queries and credential reads.
//   - db: the database.
//   - creds: the secrets store.
//   - registrar: receives the sources.
//   - client: the HTTP client.
//
// Returns:
//   - error: the failures, joined, or nil.
func Register(
	ctx context.Context, db *store.Store, creds secrets.Store, registrar Registrar, client *http.Client,
) error {
	all, err := accounts.List(ctx, db)
	if err != nil {
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}

	var errs []error

	for i := range all {
		src, connectErr := Connect(ctx, creds, &all[i], client)
		if connectErr != nil {
			errs = append(errs, fmt.Errorf("connect %s: %w", all[i].Name, connectErr))

			continue
		}

		registrar.Register(Key(&all[i]), src)
	}

	return errors.Join(errs...)
}

// Sync copies every song of an account into the library, replacing what an earlier sync left.
//
// Parameters:
//   - ctx: bounds the requests and the write.
//   - db: the database.
//   - creds: the secrets store.
//   - acct: the account.
//   - client: the HTTP client.
//
// Returns:
//   - int: how many songs the library now holds for the account.
//   - error: the credentials, request or write failure.
func Sync(
	ctx context.Context, db *store.Store, creds secrets.Store, acct *accounts.Account, client *http.Client,
) (int, error) {
	sub, err := subsonicClient(ctx, creds, acct, client)
	if err != nil {
		return 0, err
	}

	err = recordServer(ctx, db, sub, acct)
	if err != nil {
		return 0, fmt.Errorf("sync %s: %w", acct.Name, err)
	}

	tracks, err := allTracks(ctx, sub)
	if err != nil {
		return 0, fmt.Errorf("sync %s: %w", acct.Name, err)
	}

	err = library.ReplaceSource(ctx, db, acct.ID, tracks)
	if err != nil {
		return 0, fmt.Errorf("sync %s: %w", acct.Name, err)
	}

	return len(tracks), nil
}

// allTracks fetches every song of a server, page by page.
//
// Parameters:
//   - ctx: bounds the requests.
//   - sub: the server's client.
//
// Returns:
//   - []library.Track: the songs as tracks.
//   - error: the request failure.
func allTracks(ctx context.Context, sub *subsonic.Client) ([]library.Track, error) {
	var tracks []library.Track

	for offset := 0; ; offset += pageSize {
		page, err := songs(ctx, sub, offset)
		if err != nil {
			return nil, err
		}

		for i := range page {
			tracks = append(tracks, trackOf(&page[i]))
		}

		if len(page) < pageSize {
			return tracks, nil
		}
	}
}

// recordServer pings the server and records the software it reports when that changed, such
// as for a source added before gofi recorded it.
//
// Parameters:
//   - ctx: bounds the ping and the write.
//   - db: the database.
//   - sub: the server's client.
//   - acct: the source.
//
// Returns:
//   - error: the ping or write failure.
func recordServer(ctx context.Context, db *store.Store, sub *subsonic.Client, acct *accounts.Account) error {
	server, err := ping(ctx, sub)
	if err != nil {
		return err
	}

	if server.Type == "" || server.Type == acct.Server {
		return nil
	}

	return accounts.SetServer(ctx, db, acct.ID, server.Type) //nolint:wrapcheck // The caller names the source.
}

// ping checks the server within the API timeout.
//
// Parameters:
//   - ctx: the parent context.
//   - sub: the server's client.
//
// Returns:
//   - subsonic.Server: what the server reports.
//   - error: the request failure.
func ping(ctx context.Context, sub *subsonic.Client) (subsonic.Server, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	server, err := sub.Ping(ctx)
	if err != nil {
		return subsonic.Server{}, err //nolint:wrapcheck // The caller names the source.
	}

	return server, nil
}

// songs fetches one page of songs within the API timeout.
//
// Parameters:
//   - ctx: the parent context.
//   - sub: the server's client.
//   - offset: how many songs to skip.
//
// Returns:
//   - []subsonic.Song: the page.
//   - error: the request failure.
func songs(ctx context.Context, sub *subsonic.Client, offset int) ([]subsonic.Song, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	page, err := sub.Songs(ctx, offset, pageSize)
	if err != nil {
		return nil, err //nolint:wrapcheck // The caller names the source.
	}

	return page, nil
}

// subsonicClient builds a client for a Subsonic account from its stored credentials.
//
// Parameters:
//   - ctx: bounds reading the credentials.
//   - creds: the secrets store.
//   - acct: the account.
//   - client: the HTTP client.
//
// Returns:
//   - *subsonic.Client: the client.
//   - error: [ErrUnknownKind], or the credentials failure.
func subsonicClient(
	ctx context.Context, creds secrets.Store, acct *accounts.Account, client *http.Client,
) (*subsonic.Client, error) {
	if acct.Kind != KindSubsonic {
		return nil, fmt.Errorf("%w: %q", ErrUnknownKind, acct.Kind)
	}

	fields, err := accounts.Credentials(ctx, creds, acct)
	if err != nil {
		return nil, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	auth, err := subsonic.AuthFromFields(acct.User, fields)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", acct.Name, err)
	}

	sub, err := subsonic.New(acct.URL, auth, client)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", acct.Name, err)
	}

	return sub, nil
}

// trackOf turns a song into a library track.
//
// Parameters:
//   - song: the song.
//
// Returns:
//   - library.Track: the track, without the source fields that ReplaceSource sets.
func trackOf(song *subsonic.Song) library.Track {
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
