// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/cache"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/signin/oauth"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/auth"
)

// service plays, searches, and lists one SoundCloud account. Every item it lists has its key, and
// its refs are URNs. Build one service for each account in a process, so one session spends the
// account's refresh tokens. It is safe for concurrent use.
type service struct {
	// api reads the API as the account.
	api *api
	// media fetches the audio and the artwork from the CDN, without the account's token.
	media *http.Client
	// known remembers what the listings said of each track and playlist.
	known *notes
	// lists keeps the last listing of the account's playlists for ten minutes. Each page comes from
	// it, in any order.
	lists cache.Kept[listing]
	// key is the source's key in a [source.Registry], such as soundcloud:4.
	key string
}

// card is what the Sources view's card says about the account.
type card struct {
	// User is the account's username.
	User string
	// Playlists is how many playlists the Playlists view lists, Likes and Reposts among them.
	Playlists int
}

// note is what the listings said of a track or a playlist.
type note struct {
	// artwork is the artwork's address at the API's default size, or "".
	artwork string
	// access is how much of the track the source plays.
	access catalog.Availability
}

// noted is one ref's note, linked to its neighbors in the order the refs were listed.
type noted struct {
	// asked is when the listing the note comes from was asked for.
	asked time.Time
	// listed is when the ref was last in a listing.
	listed time.Time
	// older is the neighbor listed before it, or nil for the oldest.
	older *noted
	// newer is the neighbor listed after it, or nil for the newest.
	newer *noted
	// ref identifies the track or playlist the note is about.
	ref string
	// found is what the listing said of it.
	found note
}

// notes remembers what the listings said, by ref, of the 20,000 refs listed last and of every ref listed
// in the last 11 minutes.
type notes struct {
	// byRef maps each ref to its note.
	byRef map[string]*noted
	// oldest is the ref listed longest ago, or nil when none is held.
	oldest *noted
	// newest is the ref listed last, or nil when none is held.
	newest *noted
	// mu guards the notes.
	mu sync.Mutex
}

// How much the listing notes remember.
const (
	// maxNotes is how many of the refs listed last keep their notes at any age.
	maxNotes = 20000
	// noteTTL is how long every ref keeps its note. A playlist that opens from the source's cache is not
	// noted again. The cache keeps its tracks for 10 minutes, and their notes stay a minute longer.
	noteTTL = cache.DefaultTTL + time.Minute
)

var (
	_ source.Source              = (*service)(nil)
	_ source.Seeker              = (*service)(nil)
	_ source.Browser             = (*service)(nil)
	_ source.PlaylistBrowser     = (*service)(nil)
	_ source.ArtFetcher          = (*service)(nil)
	_ source.AvailabilityChecker = (*service)(nil)
)

// fields are the account's credential fields.
var fields = []string{signin.FieldClientID, signin.FieldClientSecret, signin.FieldRefreshToken}

// AlbumTracks returns a playlist's tracks, since the albums a SoundCloud source lists are its
// playlists.
//
// Parameters:
//   - ctx: bounds the calls.
//   - album: the playlist's ref.
//
// Returns:
//   - []catalog.Track: the tracks.
//   - error: an error for a ref that is no playlist, or as the API calls return.
func (s *service) AlbumTracks(ctx context.Context, album string) ([]catalog.Track, error) {
	return s.PlaylistTracks(ctx, album)
}

// Albums lists no albums. SoundCloud keeps playlists instead, and the source lists them as
// playlists.
//
// Parameters:
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Album]: an empty page.
//   - error: [catalog.ErrUnsupportedSort] for any order but [catalog.SortAdded].
func (s *service) Albums(_ context.Context, query catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	return source.NoAlbums(query)
}

// Availability returns how much of a track the source plays.
//
// Parameters:
//   - ref: the track's URN.
//
// Returns:
//   - catalog.Availability: [catalog.PreviewOnly] or [catalog.Unavailable] for a track SoundCloud
//     serves as a preview or blocks, or [catalog.Available].
func (s *service) Availability(ref string) catalog.Availability {
	found, _ := s.known.get(ref)

	return found.access
}

// summary returns the account's username and how many playlists the Playlists view lists for it, Likes
// and Reposts among them. Both come from the kept listing. It reads a new one when none is kept.
//
// Parameters:
//   - ctx: bounds the calls.
//
// Returns:
//   - card: the username and the count.
//   - error: the calls' failure, or the secrets store's failure to keep a renewed refresh token.
//     The calls' failure matches [source.ErrSignIn] when signing in again fixes it. The store's
//     failure leaves the account working until gofi quits.
func (s *service) summary(ctx context.Context) (card, error) {
	found, err := s.lists.Load(ctx, s.listing)
	if err != nil {
		return card{}, err //nolint:wrapcheck // The listing's failure says what failed.
	}

	err = s.api.session.Unsaved()
	if err != nil {
		return card{}, fmt.Errorf("SoundCloud: %w", err)
	}

	return card{User: found.user, Playlists: len(found.pinned) + len(found.own)}, nil
}

// String writes the summary as the card and source test show it.
//
// Returns:
//   - string: such as nick, 1 playlist, or nick, 5 playlists.
func (s card) String() string {
	return s.User + ", " + format.Plural(s.Playlists, "playlist")
}

// newService returns the source of a signed-in account.
//
// Parameters:
//   - client: the HTTP client. The API gets guarded copies, and the CDN a copy that sends
//     requests to SoundCloud's CDN hosts alone.
//   - session: the account's session.
//   - base: the API's address.
//   - key: the source's key.
//
// Returns:
//   - *service: the source.
//   - error: [auth.ErrBadResponse] for an API address that does not parse.
func newService(client *http.Client, session *oauth.Session, base, key string) (*service, error) {
	reader, err := newAPI(client, session, base)
	if err != nil {
		return nil, err
	}

	return &service{
		api: reader, media: httpx.Pinned(client, reader.onCDN), known: newNotes(), lists: cache.Kept[listing]{},
		key: key,
	}, nil
}

// newNotes returns empty notes.
//
// Returns:
//   - *notes: the notes.
func newNotes() *notes {
	return &notes{byRef: map[string]*noted{}, oldest: nil, newest: nil, mu: sync.Mutex{}}
}

// get returns what the listings said of a ref.
//
// Parameters:
//   - ref: the ref.
//
// Returns:
//   - note: the note, or the zero note.
//   - bool: whether the notes remember the ref.
func (n *notes) get(ref string) (note, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()

	held, ok := n.byRef[ref]
	if !ok {
		return note{}, false
	}

	return held.found, true
}

// keep remembers what a listing said of a ref, as the ref listed last. Past 20,000 refs it forgets
// those listed longest ago, once they were listed more than 11 minutes ago.
//
// A listing that was asked for first can answer last. Its note does not replace the newer one.
//
// Parameters:
//   - ref: the ref.
//   - found: the note.
//   - asked: when the listing was asked for.
func (n *notes) keep(ref string, found note, asked time.Time) {
	n.mu.Lock()
	defer n.mu.Unlock()

	now := time.Now()

	held, ok := n.byRef[ref]
	if !ok {
		held = &noted{asked: asked, listed: now, older: nil, newer: nil, ref: ref, found: found}
		n.byRef[ref] = held
	} else {
		n.unlink(held)

		held.listed = now
		if !asked.Before(held.asked) {
			held.asked, held.found = asked, found
		}
	}

	n.push(held)

	for len(n.byRef) > maxNotes && now.Sub(n.oldest.listed) > noteTTL {
		oldest := n.oldest
		n.unlink(oldest)
		delete(n.byRef, oldest.ref)
	}
}

// push links a note in as the ref listed last. The caller holds mu.
//
// Parameters:
//   - held: the note, linked to no other.
func (n *notes) push(held *noted) {
	held.older = n.newest
	if n.newest != nil {
		n.newest.newer = held
	} else {
		n.oldest = held
	}

	n.newest = held
}

// unlink takes a note out of the order, joining the notes on either side of it. The caller holds
// mu.
//
// Parameters:
//   - held: the note.
func (n *notes) unlink(held *noted) {
	if held.older != nil {
		held.older.newer = held.newer
	} else {
		n.oldest = held.newer
	}

	if held.newer != nil {
		held.newer.older = held.older
	} else {
		n.newest = held.older
	}

	held.older, held.newer = nil, nil
}

// refused reports whether an error is SoundCloud refusing a track to the account.
//
// Parameters:
//   - err: the error.
//
// Returns:
//   - bool: whether the API refused or did not find the track.
func refused(err error) bool {
	return errors.Is(err, errForbidden) || errors.Is(err, errNotFound)
}

// connect returns the source of a SoundCloud account, keyed by its [accounts.Account.Key], from its
// stored credentials. It sends no request until the first call, which renews the access token.
//
// Parameters:
//   - ctx: bounds the credential reads.
//   - creds: the secrets store, which also keeps the refresh tokens renewals give.
//   - acct: the SoundCloud account.
//   - client: the HTTP client, such as one from [httpx.NewClient].
//   - base: the base URL of a server with SoundCloud's paths, such as the end-to-end tests' fake,
//     or "" for SoundCloud.
//
// Returns:
//   - *service: the source.
//   - error: [secrets.ErrUnavailable] for a nil store, or the credential read's failure. The read's
//     failure matches [source.ErrSignIn] when signing in again fixes it, such as for a missing
//     credential.
func connect(
	ctx context.Context, creds secrets.Store, acct *accounts.Account, client *http.Client, base string,
) (*service, error) {
	if creds == nil {
		return nil, fmt.Errorf("connect %s: read the SoundCloud sign-in: %w", acct.Name, secrets.ErrUnavailable)
	}

	values := make(map[string]secrets.Secret, len(fields))

	for _, field := range fields {
		value, err := creds.Get(ctx, secrets.Item(acct.ID, field))
		if err != nil {
			err = fmt.Errorf("connect %s: read the SoundCloud sign-in: %s: %w", acct.Name, field, err)

			return nil, source.MarkSignIn(err, auth.ErrSignedOut)
		}

		values[field] = value
	}

	endpoints, api := addresses(base)
	app := auth.NewClient(
		client, endpoints, values[signin.FieldClientID], values[signin.FieldClientSecret],
		redirectOf(acct),
	)
	keeper := oauth.StoreKeeper{Creds: creds, Item: secrets.Item(acct.ID, signin.FieldRefreshToken)}
	token := oauth.Token{
		Expires: time.Time{}, Access: secrets.Secret{}, Refresh: values[signin.FieldRefreshToken],
	}

	return newService(client, oauth.NewSession(app, keeper, &token), api, acct.Key())
}

// redirectOf returns the redirect address an account signed in with.
//
// Parameters:
//   - acct: the account.
//
// Returns:
//   - string: the address the account records, or [auth.RedirectURI].
func redirectOf(acct *accounts.Account) string {
	if redirect := acct.Extra[extraRedirect]; redirect != "" {
		return redirect
	}

	return auth.RedirectURI
}
