// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/cache"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/plex/pms"
	"github.com/nicholas-fedor/gofi/internal/source/plex/tv"
)

// server is a Plex Media Server. When the server refuses its token, it asks plex.tv for the
// server's current token with the account token and keeps it in the secrets store.
type server struct {
	// refreshedAt is when the server token was last renewed, or the zero time.
	refreshedAt time.Time
	// failedAt is when the last renewal failed, or the zero time.
	failedAt time.Time
	// failure is the last renewal's failure, or nil. Refresh reports it again during the cooldown,
	// and on every later call once gofi's sign-in is revoked.
	failure error
	// creds keeps renewed tokens.
	creds secrets.Store
	// tv finds the server's current token.
	tv *tv.TV
	// http sends the requests.
	http *http.Client
	// stored is the server with the stored token, which is traded for a transient one.
	stored *pms.MediaServer
	// server is the server with the token in use, a transient one once traded, or nil before.
	server *pms.MediaServer
	// tokens has one slot.
	//
	// A call takes it while it reads or changes the tokens in use and what the last renewal left.
	// That is when it ran, its failure, and whether the server issues transient tokens. A waiting
	// caller can give up when its context ends.
	tokens chan struct{}
	// ratingKeys maps the part keys saved as the Refs of the tracks reported to their rating keys,
	// so each track is looked up once.
	ratingKeys map[string]string
	// playlistArt maps the rating key of each listed playlist with an image to the image's server
	// path, so [source.ArtFetcher.Art] fetches a playlist's image by its Ref.
	playlistArt map[string]string
	// account is the account token, which lists the account's servers and their tokens.
	account secrets.Secret
	// articles returns the articles names sort without where gofi sorts an artist's albums.
	articles func() catalog.Articles
	// key is the source key the server's artists, albums, and tracks carry.
	key string
	// acct is the source.
	acct accounts.Account
	// sections keeps the server's music libraries between listings.
	sections cache.Kept[[]pms.Section]
	// mu guards ratingKeys and playlistArt.
	mu sync.Mutex
	// noTransient records that the server will not issue transient tokens, so none is asked for
	// again and the stored token serves every request.
	noTransient bool
}

// Server timing.
const (
	// refreshCooldown is how soon after a renewal another one reuses it, so parallel calls that all
	// see an expired token renew it once, since plex.tv rate-limits renewals.
	refreshCooldown = 30 * time.Second
	// listTimeout bounds one album listing. A large library's first sorted listing can take tens
	// of seconds while the server builds it.
	listTimeout = 2 * time.Minute
)

var (
	_ source.Server          = (*server)(nil)
	_ connector              = (*server)(nil)
	_ source.Searcher        = (*server)(nil)
	_ source.ArtistBrowser   = (*server)(nil)
	_ source.TrackBrowser    = (*server)(nil)
	_ source.PlaylistBrowser = (*server)(nil)
)

// newServer builds a Plex server from an account's tokens, key, and details.
//
// Parameters:
//   - acct: the account.
//   - fields: the stored credential fields.
//   - creds: the secrets store.
//   - client: the HTTP client.
//
// Returns:
//   - *server: the server.
//   - error: [accounts.ErrMissingDetails], or a bad address.
func newServer(
	acct *accounts.Account, fields map[string]secrets.Secret, creds secrets.Store, client *http.Client,
) (*server, error) {
	clientID, machineID := acct.Extra[tv.ExtraClient], acct.Extra[tv.ExtraMachine]
	if fields[tv.FieldToken].Empty() || fields[tv.FieldAccount].Empty() || clientID == "" || machineID == "" {
		return nil, fmt.Errorf("%s: %w", acct.Name, accounts.ErrMissingDetails)
	}

	plexTV, err := tv.NewTV(client, cmp.Or(acct.Extra[tv.ExtraTV], tv.DefaultTV), clientID)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", acct.Name, err)
	}

	media, err := pms.NewMediaServer(client, acct.URL, clientID, fields[tv.FieldToken])
	if err != nil {
		return nil, fmt.Errorf("%s: %w", acct.Name, err)
	}

	return &server{
		tv: plexTV, account: fields[tv.FieldAccount], creds: creds, http: client, stored: media, server: nil,
		acct: *acct, key: acct.Key(), refreshedAt: time.Time{}, failedAt: time.Time{}, failure: nil,
		tokens: make(chan struct{}, 1), noTransient: false, ratingKeys: make(map[string]string),
		playlistArt: make(map[string]string), sections: cache.Kept[[]pms.Section]{}, articles: catalog.DefaultArticles,
		mu: sync.Mutex{},
	}, nil
}

// Current returns the server with the token in use. It trades the stored token for a transient one
// first, so the server does not ask plex.tv about every request.
//
// Parameters:
//   - ctx: bounds the trade.
//
// Returns:
//   - *pms.MediaServer: the server.
//   - error: [tv.ErrSignedOut] once gofi's sign-in was revoked. The context's end while waiting for
//     another call's renewal. Otherwise it is the trade failure, for which Refresh handles an
//     expired stored token.
func (s *server) Current(ctx context.Context) (*pms.MediaServer, error) {
	err := s.lock(ctx)
	if err != nil {
		return nil, err
	}

	defer s.unlock()

	if errors.Is(s.failure, tv.ErrSignedOut) {
		return nil, s.failure
	}

	if s.server != nil {
		return s.server, nil
	}

	transient, err := s.trade(ctx, s.stored)

	switch {
	case errors.Is(err, pms.ErrExpired):
		// The stored token is refused. Using it makes the call fail the same way, and WithRefresh
		// then renews it.
		return s.stored, nil
	case err != nil:
		return nil, err
	default:
		s.server = transient

		return transient, nil
	}
}

// Describe checks the server and its token.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//
// Returns:
//   - string: "plex".
//   - error: the call failure.
func (s *server) Describe(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	_, err := withRefresh(ctx, s, func(server *pms.MediaServer) (string, error) {
		machine, _, identityErr := server.Identity(ctx)
		if identityErr != nil {
			return "", fmt.Errorf("check server: %w", identityErr)
		}

		return machine, nil
	})
	if err != nil {
		return "", err
	}

	return accounts.KindPlex, nil
}

// Forget drops the music sections the server keeps, and its next listing requests them again.
func (s *server) Forget() {
	s.sections.Forget()
}

// Marker asks the server what its music libraries say of their content. That is each library's key
// with the value the server changes when the library's content does, and the time of its last scan.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//
// Returns:
//   - string: the marker.
//   - error: [source.ErrLibraryBusy] while the server scans a music library, or the call failure.
func (s *server) Marker(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	sections, err := withRefresh(ctx, s, func(server *pms.MediaServer) ([]pms.Section, error) {
		return server.MusicSections(ctx)
	})
	if err != nil {
		return "", err
	}

	marks := make([]string, 0, len(sections))

	for i := range sections {
		if sections[i].Refreshing {
			return "", source.ErrLibraryBusy
		}

		marks = append(marks, sections[i].Key+":"+strconv.FormatInt(sections[i].ContentChangedAt, 10)+
			":"+strconv.FormatInt(sections[i].ScannedAt, 10))
	}

	return strings.Join(marks, ","), nil
}

// Orders returns the orders the server lists in beyond the album orders every server offers, all
// through the sort media query:
//   - every album order but the random one, the other way.
//   - artists by name or by when it added them, each either way.
//   - every track order, each either way.
//
// Each library runs the order, and the libraries come in the server's order.
//
// Returns:
//   - source.Orders: the orders.
func (s *server) Orders() source.Orders {
	return source.Orders{
		Reversible: []catalog.AlbumSort{
			catalog.SortAdded, catalog.SortName, catalog.SortArtist, catalog.SortYear, catalog.SortPlays,
		},
		Artists: []catalog.ArtistSort{catalog.ArtistName, catalog.ArtistAdded},
		Tracks:  catalog.TrackSorts(),
	}
}

// Refresh gets a working token after the server refused the one in use. That is a new transient
// token when the stored one still works, or else the server's current token from plex.tv.
//
// Parameters:
//   - ctx: bounds the calls.
//
// Returns:
//   - *pms.MediaServer: the server with a working token.
//   - error: [tv.ErrSignedOut] when gofi's sign-in was revoked, the last failure again during the
//     cooldown, the context's end while waiting for another call's renewal, or else the failure.
func (s *server) Refresh(ctx context.Context) (*pms.MediaServer, error) {
	err := s.lock(ctx)
	if err != nil {
		return nil, err
	}

	defer s.unlock()

	if !s.refreshedAt.IsZero() && time.Since(s.refreshedAt) < refreshCooldown && s.server != nil {
		return s.server, nil
	}

	if s.failing() {
		return nil, s.failure
	}

	if transient, ok := s.retrade(ctx); ok {
		return transient, nil
	}

	media, err := s.renew(ctx)
	if err != nil {
		s.failure, s.failedAt = err, time.Now()

		return nil, err
	}

	s.stored = media

	transient, err := s.trade(ctx, media)
	if err != nil {
		transient = media
	}

	s.server, s.refreshedAt, s.failure = transient, time.Now(), nil

	return transient, nil
}

// Source returns the playback source.
//
// Returns:
//   - source.Seekable: the source.
func (s *server) Source() source.Seekable { //nolint:ireturn // The source.Server interface returns it.
	return newPlayer(s)
}

// Stars returns nil, since a Plex server keeps no favorites of its user. gofi keeps the favorites
// of the server's items alone.
//
// Returns:
//   - source.Starrer: nil.
func (s *server) Stars() source.Starrer { //nolint:ireturn // The source.Server interface returns it.
	return nil
}
