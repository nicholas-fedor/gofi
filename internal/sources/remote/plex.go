// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
)

// plexServer is a Plex Media Server. It renews its tokens when the server says they expired and
// keeps the new ones in the secrets store.
type plexServer struct {
	// refreshedAt is when the tokens were last renewed, or the zero time.
	refreshedAt time.Time
	// creds keeps renewed tokens.
	creds secrets.Store
	// tv renews the account token and finds the server's new token.
	tv *plex.TV
	// http sends the requests.
	http *http.Client
	// stored is the server with the stored token, which is traded for a transient one.
	stored *plex.Server
	// server is the server with the token in use, a transient one once traded, or nil before.
	server *plex.Server
	// layout is where each music section's tracks start, built on first use.
	layout []plexSection
	// acct is the source.
	acct accounts.Account
	// mu guards stored, server, layout, refreshedAt and noTransient.
	mu sync.Mutex
	// layoutMu makes one caller build the layout while the others wait for it.
	layoutMu sync.Mutex
	// noTransient records that the server will not issue transient tokens, so none is asked for
	// again and the stored token serves every request.
	noTransient bool
}

// plexSection is one music library and its place in the source's track list.
type plexSection struct {
	// key identifies the section.
	key string
	// start is the offset of the section's first track in the source's list.
	start int
	// total is the number of tracks in the section.
	total int
}

// Plex source details.
const (
	// KindPlex names Plex Media Servers.
	KindPlex = "plex"
	// FieldPlexToken is the credential field holding the server's access token.
	FieldPlexToken = FieldJellyfinToken
	// FieldPlexAccount is the credential field holding the account JWT.
	FieldPlexAccount = "jwt"
	// FieldPlexKey is the credential field holding the device key.
	FieldPlexKey = "key"
	// ExtraPlexClient is the extra detail holding gofi's client identifier.
	ExtraPlexClient = "clientId"
	// ExtraPlexMachine is the extra detail holding the server's machine identifier.
	ExtraPlexMachine = "machineId"
	// ExtraPlexTV overrides the plex.tv address, for tests.
	ExtraPlexTV = "plexTv"
	// refreshCooldown is how soon after a renewal another one reuses it, so parallel syncs that
	// all see an expired token renew it once. plex.tv rate-limits renewals.
	refreshCooldown = 30 * time.Second
	// listTimeout bounds one track listing. A large library's first listing can take tens of
	// seconds while the server builds it.
	listTimeout = 2 * time.Minute
)

var (
	_ Server         = (*plexServer)(nil)
	_ plex.Connector = (*plexServer)(nil)
)

// newPlexServer builds a Plex server from an account's tokens, key and details.
//
// Parameters:
//   - acct: the account.
//   - fields: the stored credential fields.
//   - creds: the secrets store, which keeps renewed tokens.
//   - client: the HTTP client.
//
// Returns:
//   - *plexServer: the server.
//   - error: [ErrMissingDetails], [plex.ErrBadKey], or a bad address.
func newPlexServer(
	acct *accounts.Account, fields map[string]secrets.Secret, creds secrets.Store, client *http.Client,
) (*plexServer, error) {
	clientID, machineID := acct.Extra[ExtraPlexClient], acct.Extra[ExtraPlexMachine]
	if fields[FieldPlexToken].Empty() || clientID == "" || machineID == "" {
		return nil, fmt.Errorf("%s: %w", acct.Name, ErrMissingDetails)
	}

	key, err := plex.KeyFromSecret(fields[FieldPlexKey])
	if err != nil {
		return nil, fmt.Errorf("%s: %w", acct.Name, err)
	}

	tvURL := acct.Extra[ExtraPlexTV]
	if tvURL == "" {
		tvURL = plex.DefaultTV
	}

	tv, err := plex.NewTV(client, tvURL, clientID, key)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", acct.Name, err)
	}

	pms, err := plex.NewServer(client, acct.URL, clientID, fields[FieldPlexToken])
	if err != nil {
		return nil, fmt.Errorf("%s: %w", acct.Name, err)
	}

	return &plexServer{
		tv: tv, creds: creds, http: client, stored: pms, server: nil, acct: *acct, layout: nil,
		refreshedAt: time.Time{}, mu: sync.Mutex{}, layoutMu: sync.Mutex{}, noTransient: false,
	}, nil
}

// Current returns the server with the token in use, trading the stored token for a transient
// one first, so the server does not ask plex.tv about every request.
//
// Parameters:
//   - ctx: bounds the trade.
//
// Returns:
//   - *plex.Server: the server.
//   - error: the trade failure other than an expired stored token, which Refresh handles.
func (s *plexServer) Current(ctx context.Context) (*plex.Server, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.server != nil {
		return s.server, nil
	}

	transient, err := s.trade(ctx, s.stored)

	switch {
	case errors.Is(err, plex.ErrExpired):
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
func (s *plexServer) Describe(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	_, err := plex.WithRefresh(ctx, s, func(server *plex.Server) (string, error) {
		machine, _, identityErr := server.Identity(ctx)
		if identityErr != nil {
			return "", fmt.Errorf("check server: %w", identityErr)
		}

		return machine, nil
	})
	if err != nil {
		return "", err //nolint:wrapcheck // The caller names the source.
	}

	return KindPlex, nil
}

// Page returns up to size tracks from offset on, across every music library.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//   - offset: how many tracks to skip.
//   - size: the page size.
//
// Returns:
//   - []library.Track: the tracks.
//   - error: the request failure.
func (s *plexServer) Page(ctx context.Context, offset, size int) ([]library.Track, error) {
	layout, err := s.sectionLayout(ctx)
	if err != nil {
		return nil, err
	}

	var tracks []library.Track

	for _, section := range layout {
		if len(tracks) == size {
			break
		}

		page, pageErr := s.sectionPage(ctx, section, offset, size-len(tracks))
		if pageErr != nil {
			return nil, pageErr
		}

		tracks = append(tracks, page...)
		offset = max(offset, section.start) + len(page)
	}

	return tracks, nil
}

// Refresh renews the account token with the device key, gets the server's new token, keeps
// both in the secrets store, and returns the server with the new token.
//
// Parameters:
//   - ctx: bounds the calls.
//
// Returns:
//   - *plex.Server: the server with the new token.
//   - error: the renewal failure, such as a revoked device.
func (s *plexServer) Refresh(ctx context.Context) (*plex.Server, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.refreshedAt.IsZero() && time.Since(s.refreshedAt) < refreshCooldown && s.server != nil {
		return s.server, nil
	}

	// A transient token ends when the server restarts. The stored token may still trade for a
	// new one, which needs no trip to plex.tv.
	transient, err := s.trade(ctx, s.stored)
	if err == nil {
		s.server, s.refreshedAt = transient, time.Now()

		return transient, nil
	}

	pms, err := s.renew(ctx)
	if err != nil {
		return nil, err
	}

	s.stored = pms

	transient, err = s.trade(ctx, pms)
	if err != nil {
		transient = pms
	}

	s.server, s.refreshedAt = transient, time.Now()

	return transient, nil
}

// Scan reports when the music libraries last changed, from their scan and change times.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//
// Returns:
//   - ScanState: the state.
//   - error: the call failure.
func (s *plexServer) Scan(ctx context.Context) (ScanState, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	sections, err := plex.WithRefresh(ctx, s, func(server *plex.Server) ([]plex.Section, error) {
		return server.MusicSections(ctx)
	})
	if err != nil {
		return ScanState{}, err //nolint:wrapcheck // The caller names the source.
	}

	stamps := make([]string, 0, len(sections))
	scanning := false

	for _, section := range sections {
		stamps = append(stamps, section.Key+":"+strconv.FormatInt(max(section.ScannedAt, section.ContentChangedAt), 10))
		scanning = scanning || bool(section.Refreshing)
	}

	return ScanState{LastScan: strings.Join(stamps, ","), Scanning: scanning}, nil
}

// Source returns the playback source.
//
// Returns:
//   - sources.Source: the source.
func (s *plexServer) Source() sources.Source { //nolint:ireturn // The Server interface returns it.
	return plex.NewSource(s)
}

// renew gets a new account token from plex.tv with the device key, finds the server's new
// token, and keeps both in the secrets store. The caller holds mu.
//
// Parameters:
//   - ctx: bounds the calls.
//
// Returns:
//   - *plex.Server: the server with the new stored token.
//   - error: the renewal failure, such as a revoked device.
func (s *plexServer) renew(ctx context.Context) (*plex.Server, error) {
	account, err := s.tv.Refresh(ctx)
	if err != nil {
		return nil, fmt.Errorf("renew Plex sign-in: %w", err)
	}

	token, err := s.serverToken(ctx, account)
	if err != nil {
		return nil, fmt.Errorf("renew Plex sign-in: %w", err)
	}

	pms, err := plex.NewServer(s.http, s.acct.URL, s.acct.Extra[ExtraPlexClient], token)
	if err != nil {
		return nil, fmt.Errorf("renew Plex sign-in: %w", err)
	}

	for field, value := range map[string]secrets.Secret{FieldPlexAccount: account, FieldPlexToken: token} {
		err = s.creds.Set(ctx, secrets.Item(s.acct.ID, field), value)
		if err != nil {
			return nil, fmt.Errorf("keep renewed Plex token: %w", err)
		}
	}

	return pms, nil
}

// sectionLayout lists the music libraries with their track counts, once per sync.
//
// Parameters:
//   - ctx: bounds the calls.
//
// Returns:
//   - []plexSection: the libraries in order, with their offsets.
//   - error: the call failure.
func (s *plexServer) sectionLayout(ctx context.Context) ([]plexSection, error) {
	// Parallel pages all need the layout. One builds it, and the rest wait instead of sending
	// the same slow listing again.
	s.layoutMu.Lock()
	defer s.layoutMu.Unlock()

	s.mu.Lock()

	layout := s.layout
	s.mu.Unlock()

	if layout != nil {
		return layout, nil
	}

	sections, err := plex.WithRefresh(ctx, s, func(server *plex.Server) ([]plex.Section, error) {
		callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
		defer cancel()

		return server.MusicSections(callCtx)
	})
	if err != nil {
		return nil, err //nolint:wrapcheck // The caller names the source.
	}

	layout = make([]plexSection, 0, len(sections))

	start := 0

	for _, section := range sections {
		total, countErr := plex.WithRefresh(ctx, s, func(server *plex.Server) (int, error) {
			// A page of one is enough to read the total. A page of none can mean no limit.
			callCtx, cancel := context.WithTimeout(ctx, listTimeout)
			defer cancel()

			_, count, tracksErr := server.Tracks(callCtx, section.Key, 0, 1)
			if tracksErr != nil {
				return 0, fmt.Errorf("count tracks: %w", tracksErr)
			}

			return count, nil
		})
		if countErr != nil {
			return nil, countErr //nolint:wrapcheck // The caller names the source.
		}

		layout = append(layout, plexSection{key: section.Key, start: start, total: total})

		start += total
	}

	s.mu.Lock()

	s.layout = layout
	s.mu.Unlock()

	return layout, nil
}

// sectionPage returns up to want tracks of one music library, from the source-wide offset on.
//
// Parameters:
//   - ctx: bounds the calls.
//   - section: the library and its place in the source's list.
//   - offset: the source-wide offset to start at, which may lie before the library.
//   - want: the most tracks to return.
//
// Returns:
//   - []library.Track: the tracks, none when offset lies past the library.
//   - error: the request failure.
func (s *plexServer) sectionPage(ctx context.Context, section plexSection, offset, want int) ([]library.Track, error) {
	var tracks []library.Track

	offset = max(offset, section.start)

	for len(tracks) < want && offset < section.start+section.total {
		local, count := offset-section.start, min(want-len(tracks), section.start+section.total-offset)

		page, err := plex.WithRefresh(ctx, s, func(server *plex.Server) ([]plex.Track, error) {
			callCtx, cancel := context.WithTimeout(ctx, listTimeout)
			defer cancel()

			items, _, tracksErr := server.Tracks(callCtx, section.key, local, count)
			if tracksErr != nil {
				return nil, fmt.Errorf("list tracks: %w", tracksErr)
			}

			return items, nil
		})
		if err != nil {
			return nil, err //nolint:wrapcheck // The caller names the source.
		}

		if len(page) == 0 {
			break
		}

		for i := range page {
			tracks = append(tracks, plexTrack(&page[i]))
		}

		offset += len(page)
	}

	return tracks, nil
}

// serverToken finds this server's access token on the account.
//
// Parameters:
//   - ctx: bounds the call.
//   - account: the account JWT.
//
// Returns:
//   - secrets.Secret: the server's token.
//   - error: [plex.ErrUnreachable] when the account no longer has the server, or the call failure.
func (s *plexServer) serverToken(ctx context.Context, account secrets.Secret) (secrets.Secret, error) {
	found, err := s.tv.Servers(ctx, account)
	if err != nil {
		return secrets.Secret{}, err //nolint:wrapcheck // Refresh names what failed.
	}

	for _, resource := range found {
		if resource.ClientIdentifier == s.acct.Extra[ExtraPlexMachine] && resource.AccessToken != "" {
			return secrets.New(resource.AccessToken), nil
		}
	}

	return secrets.Secret{}, plex.ErrUnreachable
}

// trade trades a server's token for a transient one. A server that refuses to issue one gets
// the token itself back, and is not asked again. The caller holds mu.
//
// Parameters:
//   - ctx: bounds the trade.
//   - server: the server with the token to trade.
//
// Returns:
//   - *plex.Server: the server with a transient token, or server itself when the server will
//     not issue one.
//   - error: [plex.ErrExpired] when the token is refused, or the call failure.
func (s *plexServer) trade(ctx context.Context, server *plex.Server) (*plex.Server, error) {
	if s.noTransient {
		return server, nil
	}

	transient, err := tradeToken(ctx, server)
	if errors.Is(err, plex.ErrForbidden) {
		s.noTransient = true

		return server, nil
	}

	if err != nil {
		return nil, err
	}

	return transient, nil
}

// tradeToken trades a server's token for a transient one, within the API timeout.
//
// Parameters:
//   - ctx: the parent context.
//   - server: the server with the token to trade.
//
// Returns:
//   - *plex.Server: the server with the transient token.
//   - error: [plex.ErrExpired] when the token is refused, or the call failure.
func tradeToken(ctx context.Context, server *plex.Server) (*plex.Server, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	transient, err := server.Transient(ctx)
	if err != nil {
		return nil, fmt.Errorf("get a transient Plex token: %w", err)
	}

	return transient, nil
}

// plexTrack turns a Plex track into a library track. A track without a file keeps its rating
// key as its reference, so it is listed but cannot play.
//
// Parameters:
//   - track: the Plex track.
//
// Returns:
//   - library.Track: the track, without the source fields that SyncSource sets.
func plexTrack(track *plex.Track) library.Track {
	ref, codec, size := "item:"+string(track.RatingKey), audio.CodecUnknown, int64(0)

	if part, ok := track.File(); ok {
		ref, codec, size = part.Key, audio.CodecForName("."+part.Container), part.Size
	}

	return library.Track{
		ModTime:     track.Added(),
		Path:        "",
		Root:        "",
		Ref:         ref,
		Title:       track.Title,
		Artist:      track.Artist(),
		Album:       track.ParentTitle,
		AlbumArtist: track.GrandparentTitle,
		Genre:       "",
		Codec:       codec.String(),
		ID:          0,
		SourceID:    0,
		Size:        size,
		Duration:    track.Length(),
		TrackNo:     track.Index,
		DiscNo:      track.ParentIndex,
		Year:        track.ReleaseYear(),
	}
}
