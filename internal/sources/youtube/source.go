// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google"
)

// Source plays, searches and lists YouTube and YouTube Music through yt-dlp. Every item it lists
// carries its key, and its refs are video and playlist IDs. How it reaches the user's account
// follows the account's [Mode]: as an anonymous viewer, through the user's browser cookies,
// which yt-dlp reads for every run, or through the YouTube Data API for the library alone.
type Source struct {
	// runner runs yt-dlp.
	runner *Runner
	// http fetches the audio and the thumbnails.
	http *http.Client
	// thumbs remembers the thumbnails of the videos and playlists listed.
	thumbs *thumbs
	// session reads the library through the Data API in [ModeGoogle], or is nil.
	session *google.Session
	// library remembers the account's last listing of playlists.
	library *library
	// where finds the browser profile a source that reads cookies reads them from, for each run.
	where places
	// key is the source's key in a [sources.Registry], such as youtube:4.
	key string
	// login is how the source reaches the account.
	login Login
}

var (
	_ sources.Source          = (*Source)(nil)
	_ sources.Seeker          = (*Source)(nil)
	_ sources.Browser         = (*Source)(nil)
	_ sources.PlaylistBrowser = (*Source)(nil)
	_ sources.ArtFetcher      = (*Source)(nil)
	_ search.KindSearcher     = (*Source)(nil)
)

// New returns a source that reads YouTube as an anonymous viewer, through runner and client.
//
// Parameters:
//   - runner: runs yt-dlp, from [FindRunner].
//   - client: the HTTP client, usually [httpx.NewClient].
//   - key: the key the source is registered under, which its items carry.
//
// Returns:
//   - *Source: the source.
func New(runner *Runner, client *http.Client, key string) *Source {
	return &Source{
		runner: runner, http: client, thumbs: newThumbs(), session: nil, library: newLibrary(), key: key,
		login: Login{Cookies: Cookies{Browser: "", Profile: ""}, Channel: "", Mode: ModeNone},
		where: systemPlaces(),
	}
}

// Connect returns the source of a YouTube account, keyed by its [remote.Key], which reaches the
// account as its [Login] says. It sends no request. Only a Google account reads the secrets
// store: its client ID, client secret and refresh token. An account with no account or cookies
// never opens it, so creds may be nil for them.
//
// Parameters:
//   - ctx: bounds the credential reads.
//   - creds: the secrets store, or nil for an account that keeps no credentials.
//   - acct: the YouTube account.
//   - runner: runs yt-dlp, from [FindRunner].
//   - client: the HTTP client, usually [httpx.NewClient].
//
// Returns:
//   - *Source: the source.
//   - error: [ErrBadLogin], [ErrBadBrowser] or [ErrBadProfile] for an account gofi cannot read,
//     or the credential read's failure, which matches [remote.ErrSignIn] when signing in again
//     fixes it, such as a missing credential or an unavailable store.
func Connect(
	ctx context.Context, creds secrets.Store, acct *accounts.Account, runner *Runner, client *http.Client,
) (*Source, error) {
	login, err := LoginOf(acct)
	if err != nil {
		return nil, err
	}

	src := New(runner, client, remote.Key(acct))

	src.login = login

	switch login.Mode {
	case ModeCookies:
		// Each run resolves the browser and profile, through [Source.args].
	case ModeGoogle:
		src.session, err = googleSession(ctx, creds, acct, client)
		if err != nil {
			return nil, fmt.Errorf("connect %s: %w", acct.Name, err)
		}
	case ModeNone:
		// An anonymous viewer keeps nothing.
	default:
		return nil, fmt.Errorf("%w: %s", ErrBadLogin, acct.Name)
	}

	return src, nil
}

// AlbumTracks returns the videos of a playlist, since the albums a YouTube source lists are
// playlists.
//
// Parameters:
//   - ctx: bounds the run.
//   - album: the playlist ID.
//
// Returns:
//   - []sources.Track: the playable videos, in playlist order.
//   - error: as [Source.PlaylistTracks] returns.
func (s *Source) AlbumTracks(ctx context.Context, album string) ([]sources.Track, error) {
	return s.PlaylistTracks(ctx, album)
}

// Albums lists no albums: YouTube has playlists rather than albums, which [Source.Playlists]
// lists.
//
// Parameters:
//   - _: the context, which an empty listing does not need.
//   - query: the page.
//
// Returns:
//   - sources.Page[sources.Album]: an empty page.
//   - error: [sources.ErrUnsupportedSort] for any order but [sources.SortAdded].
func (s *Source) Albums(_ context.Context, query sources.AlbumQuery) (sources.Page[sources.Album], error) {
	if query.Sort != sources.SortAdded {
		return sources.Page[sources.Album]{}, fmt.Errorf("%w: %s", sources.ErrUnsupportedSort, query.Sort)
	}

	return sources.Page[sources.Album]{Items: nil, Total: 0}, nil
}

// Describe checks that yt-dlp runs, and with an account, that the account's playlists list.
//
// Parameters:
//   - ctx: bounds the run and the listing.
//
// Returns:
//   - string: such as yt-dlp 2026.08.19, or yt-dlp 2026.08.19, cookies from Firefox, 14
//     playlists.
//   - error: the run's failure, or the listing's, which matches [remote.ErrSignIn] when signing
//     in again fixes it.
func (s *Source) Describe(ctx context.Context) (string, error) {
	version, err := s.runner.Version(ctx)
	if err != nil {
		return "", err
	}

	described := ytdlpFile + " " + version
	if s.login.Mode == ModeNone {
		return described, nil
	}

	all, err := s.listing(ctx)
	if err != nil {
		return "", err
	}

	login := s.Login()

	return strings.Join([]string{described, login.Summary(), playlistCount(len(all))}, ", "), nil
}

// Login returns how the source reaches the account, with the channel name the last listing of
// a Google account read.
//
// Returns:
//   - Login: the sign-in.
func (s *Source) Login() Login {
	login := s.login
	if channel, ok := s.library.channelName(); ok {
		login.Channel = channel
	}

	return login
}

// Open resolves a video's audio and starts its stream. The audio is fetched in ranges by gofi
// itself when yt-dlp gives a plain HTTPS media URL that needs no cookies and the first range
// answers. Otherwise, as for a live stream, a URL that needs cookies or one YouTube refuses,
// yt-dlp downloads the audio to its output, which the stream reads instead.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the video ID.
//
// Returns:
//   - *sources.Stream: the audio, read ahead, named by its format so ffmpeg decodes it.
//   - error: [ErrBadRef], or the resolve or start failure.
func (s *Source) Open(ctx context.Context, ref string) (*sources.Stream, error) {
	file, err := s.resolve(ctx, ref, audioFormat)
	if err != nil {
		return nil, err
	}

	if !file.fetchable() {
		return s.openPipe(ctx, ref, file)
	}

	body := newRangedReader(ctx, s, ref, file, 0)

	err = body.request()
	if err != nil {
		_ = body.Close()

		if ctx.Err() != nil {
			return nil, fmt.Errorf("open %s: %w", ref, context.Cause(ctx))
		}

		return s.openPipe(ctx, ref, file)
	}

	return &sources.Stream{
		Body: httpx.NewReadAhead(body, 0), Redial: nil, Name: file.name(), Start: 0, Length: file.duration,
	}, nil
}

// list runs yt-dlp for a flat listing and remembers the thumbnails of its entries.
//
// Parameters:
//   - ctx: bounds the run.
//   - args: the run's arguments.
//
// Returns:
//   - entry: the listing.
//   - error: [ErrBadOutput], or the run's failure.
func (s *Source) list(ctx context.Context, args []string) (entry, error) {
	out, err := s.runner.output(ctx, args)
	if err != nil {
		return entry{}, err
	}

	listing, err := decodeEntry(lastLine(out))
	if err != nil {
		return entry{}, err
	}

	if listing.ID != "" && len(listing.Thumbnails) > 0 {
		s.thumbs.keep(listing.ID, listing.Thumbnails)
	}

	for i := range listing.Entries {
		s.thumbs.keep(listing.Entries[i].ID, listing.Entries[i].Thumbnails)
	}

	return listing, nil
}

// locked returns the availabilities of the videos the source's viewer cannot play: those that
// need an account, a membership or Premium, for an anonymous viewer, and none for one signed in
// through browser cookies, whose account YouTube judges when the video opens.
//
// Returns:
//   - []string: the availabilities.
func (s *Source) locked() []string {
	if s.login.Mode == ModeCookies {
		return nil
	}

	return lockedAvailability
}

// openPipe streams a video's audio through yt-dlp's output, for media gofi does not fetch
// itself.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the video ID.
//   - file: the resolved format, whose ID the download keeps to.
//
// Returns:
//   - *sources.Stream: the audio, read ahead.
//   - error: the start failure.
func (s *Source) openPipe(ctx context.Context, ref string, file *media) (*sources.Stream, error) {
	page, err := videoPage(ref)
	if err != nil {
		return nil, err
	}

	selector := file.formatID
	if selector == "" {
		selector = audioFormat
	}

	args, err := s.args()
	if err != nil {
		return nil, err
	}

	body, err := s.runner.pipe(ctx, args.pipe(page, selector))
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", ref, err)
	}

	return &sources.Stream{
		Body: httpx.NewReadAhead(body, 0), Redial: nil, Name: file.name(), Start: 0, Length: file.duration,
	}, nil
}

// googleSession returns the Data API session of a Google account from its stored credentials.
//
// Parameters:
//   - ctx: bounds the reads.
//   - creds: the secrets store, or nil when none could be opened.
//   - acct: the account.
//   - client: the HTTP client.
//
// Returns:
//   - *google.Session: the session, which renews its access token on its first call.
//   - error: the read's failure, matching [remote.ErrSignIn], or [secrets.ErrUnavailable] for a
//     nil store.
func googleSession(
	ctx context.Context, creds secrets.Store, acct *accounts.Account, client *http.Client,
) (*google.Session, error) {
	if creds == nil {
		return nil, fmt.Errorf("read the Google sign-in: %w", secrets.ErrUnavailable)
	}

	values := make(map[string]secrets.Secret, len(googleFields))

	for _, field := range googleFields {
		value, err := creds.Get(ctx, secrets.Item(acct.ID, field))
		if err != nil {
			return nil, signedOut(fmt.Errorf("read the Google sign-in: %s: %w", field, err))
		}

		values[field] = value
	}

	token := google.Token{Expires: time.Time{}, Access: secrets.Secret{}, Refresh: values[FieldRefreshToken]}

	return google.NewClient(client, values[FieldClientID], values[FieldClientSecret]).Session(&token), nil
}

// signedOut marks a failure that signing in again fixes with [remote.ErrSignIn], so the Sources
// view shows the source's sign-in status as it does a server's: a sign-in Google no longer
// accepts, or a credential missing from the secrets store.
//
// Parameters:
//   - err: the failure, or nil.
//
// Returns:
//   - error: err, wrapped with [remote.ErrSignIn] when signing in again fixes it.
func signedOut(err error) error {
	if err == nil || errors.Is(err, remote.ErrSignIn) {
		return err
	}

	if errors.Is(err, google.ErrSignedOut) || errors.Is(err, secrets.ErrNotFound) {
		return fmt.Errorf("%w: %w", remote.ErrSignIn, err)
	}

	return err
}

// playlistCount writes how many playlists a listing holds.
//
// Parameters:
//   - count: how many.
//
// Returns:
//   - string: such as 1 playlist or 14 playlists.
func playlistCount(count int) string {
	if count == 1 {
		return "1 playlist"
	}

	return strconv.Itoa(count) + " playlists"
}
