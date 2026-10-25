// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud/oauth"
)

// Source plays, searches and lists one SoundCloud account. Every item it lists carries its key,
// and its refs are URNs. Build one Source for each account in a process, so one session spends
// the account's refresh tokens. It is safe for concurrent use.
type Source struct {
	// api reads the API as the account.
	api *api
	// media fetches the audio and the artwork from the CDN, without the account's token.
	media *http.Client
	// known remembers what the listings said of each track and playlist.
	known *notes
	// lists remembers the last listing of the account's playlists.
	lists *listing
	// key is the source's key in a [sources.Registry], such as soundcloud:4.
	key string
}

// Summary is what the Sources view's card says about the account.
type Summary struct {
	// User is the account's username.
	User string
	// Playlists is how many playlists the Playlists view lists, Likes and Reposts among them.
	Playlists int
}

// note is what the listings said of a track or a playlist.
type note struct {
	// artwork is the artwork's address at the API's default size, or "".
	artwork string
	// duration is the track's length, or 0.
	duration time.Duration
	// access is how much of the track the source plays.
	access media.Availability
}

// notes remembers what the listings said, by ref, up to [maxNotes] refs.
type notes struct {
	// byRef holds the notes.
	byRef map[string]note
	// mu guards byRef.
	mu sync.Mutex
}

// maxNotes is the most refs [notes] remembers before it starts over.
const maxNotes = 20000

var (
	_ sources.Source              = (*Source)(nil)
	_ sources.Seeker              = (*Source)(nil)
	_ sources.Browser             = (*Source)(nil)
	_ sources.PlaylistBrowser     = (*Source)(nil)
	_ sources.ArtFetcher          = (*Source)(nil)
	_ sources.AvailabilityChecker = (*Source)(nil)
	_ search.KindSearcher         = (*Source)(nil)
)

// AlbumTracks returns a playlist's tracks, since the albums a SoundCloud source lists are its
// playlists.
//
// Parameters:
//   - ctx: bounds the calls.
//   - album: the playlist's ref.
//
// Returns:
//   - []media.Track: the tracks.
//   - error: as [Source.PlaylistTracks] returns.
func (s *Source) AlbumTracks(ctx context.Context, album string) ([]media.Track, error) {
	return s.PlaylistTracks(ctx, album)
}

// Albums lists no albums: SoundCloud has playlists, which [Source.Playlists] lists.
//
// Parameters:
//   - _: the context, which an empty listing does not need.
//   - query: the page.
//
// Returns:
//   - media.Page[media.Album]: an empty page.
//   - error: [media.ErrUnsupportedSort] for any order but [media.SortAdded].
func (s *Source) Albums(_ context.Context, query media.AlbumQuery) (media.Page[media.Album], error) {
	if query.Sort != media.SortAdded {
		return media.Page[media.Album]{}, fmt.Errorf("%w: %s", media.ErrUnsupportedSort, query.Sort)
	}

	return media.Page[media.Album]{Items: nil, Total: 0}, nil
}

// Availability returns how much of a track the source plays, as its listings last said.
//
// Parameters:
//   - ref: the track's URN.
//
// Returns:
//   - media.Availability: [media.PreviewOnly] or [media.Unavailable] for a track
//     SoundCloud serves as a preview or blocks, or [media.Available].
func (s *Source) Availability(ref string) media.Availability {
	found, _ := s.known.get(ref)

	return found.access
}

// Describe checks the account and says what the card says of it.
//
// Parameters:
//   - ctx: bounds the calls.
//
// Returns:
//   - string: such as nick, 5 playlists.
//   - error: as [Source.Summary] returns.
func (s *Source) Describe(ctx context.Context) (string, error) {
	summary, err := s.Summary(ctx)
	if err != nil {
		return "", err
	}

	return summary.String(), nil
}

// Summary reads the account's username and how many playlists the Playlists view lists for it,
// Likes and Reposts among them.
//
// Parameters:
//   - ctx: bounds the calls.
//
// Returns:
//   - Summary: the username and the count.
//   - error: the calls' failure, which matches [sources.ErrSignIn] when signing in again fixes
//     it, or the secrets store's failure to keep a renewed refresh token, which leaves the
//     account working until gofi quits.
func (s *Source) Summary(ctx context.Context) (Summary, error) {
	all, me, err := s.listing(ctx)
	if err != nil {
		return Summary{}, err
	}

	err = s.api.session.Unsaved()
	if err != nil {
		return Summary{}, err //nolint:wrapcheck // The session says what failed.
	}

	return Summary{User: me.Username, Playlists: len(all)}, nil
}

// String writes the summary as the card and source test show it.
//
// Returns:
//   - string: such as nick, 1 playlist or nick, 5 playlists.
func (s Summary) String() string {
	count := strconv.Itoa(s.Playlists) + " playlists"
	if s.Playlists == 1 {
		count = "1 playlist"
	}

	return s.User + ", " + count
}

// newSource returns the source of a signed-in account.
//
// Parameters:
//   - client: the HTTP client: the API gets guarded copies, and the CDN the client itself.
//   - session: the account's session.
//   - base: the API's address.
//   - key: the source's key.
//
// Returns:
//   - *Source: the source.
//   - error: [ErrBadResponse] for an API address that does not parse.
func newSource(client *http.Client, session *oauth.Session, base, key string) (*Source, error) {
	reader, err := newAPI(client, session, base)
	if err != nil {
		return nil, err
	}

	return &Source{api: reader, media: client, known: newNotes(), lists: newListing(), key: key}, nil
}

// newNotes returns empty notes.
//
// Returns:
//   - *notes: the notes.
func newNotes() *notes {
	return &notes{byRef: map[string]note{}, mu: sync.Mutex{}}
}

// get returns what the listings said of a ref.
//
// Parameters:
//   - ref: the ref.
//
// Returns:
//   - note: the note, or the zero note.
//   - bool: whether a listing named the ref.
func (n *notes) get(ref string) (note, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()

	found, ok := n.byRef[ref]

	return found, ok
}

// keep remembers what a listing said of a ref, starting over once [maxNotes] are held.
//
// Parameters:
//   - ref: the ref.
//   - found: the note.
func (n *notes) keep(ref string, found note) {
	n.mu.Lock()
	defer n.mu.Unlock()

	if len(n.byRef) >= maxNotes {
		n.byRef = map[string]note{}
	}

	n.byRef[ref] = found
}

// refused reports whether an error is SoundCloud refusing a track to the account, as a blocked
// one is.
//
// Parameters:
//   - err: the error.
//
// Returns:
//   - bool: whether the API refused or did not find the track.
func refused(err error) bool {
	return errors.Is(err, errForbidden) || errors.Is(err, ErrNotFound)
}
