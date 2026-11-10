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

	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ranged"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/resolve"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/signin"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/signin/oauth"
	"github.com/nicholas-fedor/gofi/internal/stream/readahead"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/google"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// Source plays, searches and lists YouTube and YouTube Music through yt-dlp. Every item it lists
// carries its key, and its refs are video and playlist IDs. How it reaches the user's account
// follows the account's [youtubelogin.Login]. It reaches it as an anonymous viewer, or through
// the user's browser cookies, which yt-dlp reads for every run. It can also reach it through the
// YouTube Data API for the playlists, or through both, with each used where it serves.
type Source struct {
	// runner runs yt-dlp.
	runner *ytdlp.Runner
	// art fetches the thumbnails, from YouTube's image hosts alone.
	art *http.Client
	// thumbs remembers the thumbnails of the videos and playlists listed.
	thumbs *thumbs
	// session reads the playlists through the Data API for a Google account, or is nil.
	session *google.Session
	// library remembers the account's last listing of playlists.
	library *library
	// resolver resolves the videos to the formats the source plays, and keeps them while their
	// URLs are fresh.
	resolver *resolve.Resolver
	// media fetches the audio in ranges, from the hosts the endpoints trust alone.
	media *ranged.Client
	// where finds the browser profile a source that reads cookies reads them from, for each run.
	where browsers.Places
	// key is the source's key in a [source.Registry], such as youtube:4.
	key string
	// login is how the source reaches the account.
	login youtubelogin.Login
	// idle is how long the audio yt-dlp downloads may send nothing before its read gives up on
	// it: [readahead.StreamIdle]. New gives the media client the same limit for its ranges.
	idle time.Duration
}

var (
	_ source.Source          = (*Source)(nil)
	_ source.Seeker          = (*Source)(nil)
	_ source.Browser         = (*Source)(nil)
	_ source.PlaylistBrowser = (*Source)(nil)
	_ source.ArtFetcher      = (*Source)(nil)
	_ source.Warmer          = (*resolve.Resolver)(nil)
)

// New returns a source that reaches YouTube as login says, through runner and client. It sends
// no request.
//
// Parameters:
//   - runner: runs yt-dlp, from [ytdlp.FindRunner].
//   - client: the HTTP client, usually [httpx.NewClient].
//   - key: the key the source is registered under, which its items carry.
//   - login: how the source reaches the account, the zero Login for an anonymous viewer.
//   - ends: where the source reaches the media, the zero Endpoints for YouTube's own hosts.
//
// Returns:
//   - *Source: the source.
func New(runner *ytdlp.Runner, client *http.Client, key string, login youtubelogin.Login, ends Endpoints) *Source {
	src := &Source{
		runner: runner, art: httpx.Pinned(client, onImageHost), thumbs: newThumbs(), session: nil,
		library: newLibrary(), resolver: nil, media: nil, where: browsers.System(), key: key, login: login,
		idle: readahead.StreamIdle,
	}

	// A source without cookies resolves every video as an anonymous viewer.
	var cookies func() (ytdlp.Args, error)

	if login.Cookies != nil {
		cookies = src.args
	}

	src.resolver = resolve.New(runner, cookies, ends.trusts)
	src.media = ranged.NewClient(httpx.Pinned(client, ends.trusts), src.resolver, src.idle)

	return src
}

// Connect returns the source of a YouTube account, keyed by its [accounts.Account.Key], which
// reaches the account as its [youtubelogin.Login] says. It sends no request. Only a Google account
// reads the secrets store: its client ID, client secret and refresh token. An account with no
// account or with cookies alone never opens it, so creds may be nil for them. A source with
// cookies resolves the browser and profile for each run, so the profile's folder is read as the
// computer has it now.
//
// Parameters:
//   - ctx: bounds the credential reads.
//   - creds: the secrets store, or nil for an account that keeps no credentials.
//   - acct: the YouTube account.
//   - runner: runs yt-dlp, from [ytdlp.FindRunner].
//   - client: the HTTP client, usually [httpx.NewClient].
//   - ends: where the source reaches Google and the media, the zero Endpoints for their own.
//
// Returns:
//   - *Source: the source.
//   - error: [youtubelogin.ErrBadLogin], [browsers.ErrUnknown] or [browsers.ErrBadProfile] for an
//     account gofi cannot read, or the credential read's failure, which matches [source.ErrSignIn]
//     when signing in again fixes it, such as a missing credential or an unavailable store.
func Connect(
	ctx context.Context, creds secrets.Store, acct *accounts.Account, runner *ytdlp.Runner, client *http.Client,
	ends Endpoints,
) (*Source, error) {
	login, err := youtubelogin.Of(acct)
	if err != nil {
		return nil, err //nolint:wrapcheck // The error says what of the sign-in gofi cannot read.
	}

	src := New(runner, client, acct.Key(), login, ends)

	if login.Google {
		src.session, err = googleSession(ctx, creds, acct, client, ends.Google)
		if err != nil {
			return nil, fmt.Errorf("connect %s: %w", acct.Name, err)
		}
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
//   - []catalog.Track: the playable videos, in playlist order.
//   - error: as [Source.PlaylistTracks] returns.
func (s *Source) AlbumTracks(ctx context.Context, album string) ([]catalog.Track, error) {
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
//   - catalog.Page[catalog.Album]: an empty page.
//   - error: [catalog.ErrUnsupportedSort] for any order but [catalog.SortAdded].
func (s *Source) Albums(_ context.Context, query catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	if query.Sort != catalog.SortAdded {
		return catalog.Page[catalog.Album]{}, fmt.Errorf("%w: %s", catalog.ErrUnsupportedSort, query.Sort)
	}

	return catalog.Page[catalog.Album]{Items: nil, Total: 0}, nil
}

// Describe checks that yt-dlp runs, and with an account, that the account's playlists list.
//
// Parameters:
//   - ctx: bounds the run and the listing.
//
// Returns:
//   - string: such as yt-dlp 2026.08.19, or yt-dlp 2026.08.19, cookies from Firefox, 14
//     playlists.
//   - error: the run's failure, or the listing's, which matches [source.ErrSignIn] when signing
//     in again fixes it.
func (s *Source) Describe(ctx context.Context) (string, error) {
	version, err := s.runner.Version(ctx)
	if err != nil {
		return "", err //nolint:wrapcheck // The run's error names yt-dlp, and the caller names the check.
	}

	described := ytdlp.Program + " " + version
	if s.login.Mode() == youtubelogin.ModeNone {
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
func (s *Source) Login() youtubelogin.Login {
	login := s.login
	if channel, ok := s.library.channelName(); ok {
		login.Channel = channel
	}

	return login
}

// Open resolves a video's audio, or takes it from the cache while its URL is fresh, and starts
// its stream. A video marked unavailable fails at once, without yt-dlp. gofi fetches the audio
// itself in ranges, without cookies, when yt-dlp gives a plain HTTPS media URL and the first
// range answers. The first range answers for a signed URL whether or not yt-dlp holds cookies
// for its host. Otherwise, as for a live stream or a URL YouTube refuses without cookies, yt-dlp
// downloads the audio to its output from what the resolve printed. It reads the browser's
// cookies when the source reads them, and the stream reads its output instead.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the video ID.
//
// Returns:
//   - *audio.Stream: the audio, read ahead, named by its format so ffmpeg decodes it.
//   - error: [links.ErrBadRef], [ytdlp.ErrUnavailable], or the resolve or start failure.
func (s *Source) Open(ctx context.Context, ref string) (*audio.Stream, error) {
	return s.play(ctx, ref, func(file *resolve.Audio) (*audio.Stream, error) {
		body, err := s.media.Open(ctx, ref, file, 0)
		if err != nil {
			return nil, err
		}

		// The ranged reader asks again for a range that sends nothing, so the read-ahead needs no
		// stall guard of its own.
		return &audio.Stream{
			Body: readahead.New(body, 0), Redial: nil, Live: nil, Codec: file.Codec(), Path: "", Start: 0,
			Length: file.Duration,
		}, nil
	})
}

// args returns the argument lists of one run of the source. A source that reads the user's
// browser cookies resolves its browser and profile for each run, so the profile's folder is
// read as the computer has it now.
//
// Returns:
//   - ytdlp.Args: the arguments.
//   - error: as [browsers.Places.Resolve] returns, naming the browser.
func (s *Source) args() (ytdlp.Args, error) {
	if s.login.Cookies == nil {
		return ytdlp.Args{}, nil
	}

	spec, err := s.where.Resolve(*s.login.Cookies)
	if err != nil {
		return ytdlp.Args{}, fmt.Errorf("read cookies: %w", err)
	}

	return ytdlp.Cookies(spec), nil
}

// list runs yt-dlp for a flat listing and remembers the thumbnails of its entries.
//
// Parameters:
//   - ctx: bounds the run.
//   - args: the run's arguments.
//
// Returns:
//   - entry: the listing.
//   - error: [ytdlp.ErrBadOutput], or the run's failure.
func (s *Source) list(ctx context.Context, args []string) (entry, error) {
	out, err := s.runner.Output(ctx, args)
	if err != nil {
		return entry{}, err //nolint:wrapcheck // The run's error names yt-dlp, and the caller names the listing.
	}

	listing, err := decodeEntry(ytdlp.LastLine(out))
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

// locked returns the availabilities of the videos the source's viewer cannot play. For an
// anonymous viewer, or one whose library alone comes from a Google account, those are the videos
// that need an account, a membership or Premium. For one that reads browser cookies there are
// none, since YouTube judges the account when the video opens.
//
// Returns:
//   - []string: the availabilities.
func (s *Source) locked() []string {
	if s.login.Cookies != nil {
		return nil
	}

	return lockedAvailability
}

// googleSession returns the Data API session of a Google account from its stored credentials.
//
// Parameters:
//   - ctx: bounds the reads.
//   - creds: the secrets store, or nil when none could be opened.
//   - acct: the account.
//   - client: the HTTP client.
//   - base: the base URL of a server with Google's paths, or "" for Google.
//
// Returns:
//   - *google.Session: the session, which renews its access token on its first call and keeps a
//     refresh token Google replaces in the store.
//   - error: the read's failure, matching [source.ErrSignIn], or [secrets.ErrUnavailable] for a
//     nil store.
func googleSession(
	ctx context.Context, creds secrets.Store, acct *accounts.Account, client *http.Client, base string,
) (*google.Session, error) {
	if creds == nil {
		return nil, fmt.Errorf("read the Google sign-in: %w", secrets.ErrUnavailable)
	}

	values := make(map[string]secrets.Secret, len(youtubelogin.GoogleFields()))

	for _, field := range youtubelogin.GoogleFields() {
		value, err := creds.Get(ctx, secrets.Item(acct.ID, field))
		if err != nil {
			return nil, signedOut(fmt.Errorf("read the Google sign-in: %s: %w", field, err))
		}

		values[field] = value
	}

	token := oauth.Token{Expires: time.Time{}, Access: secrets.Secret{}, Refresh: values[signin.FieldRefreshToken]}
	keeper := oauth.StoreKeeper{Creds: creds, Item: secrets.Item(acct.ID, signin.FieldRefreshToken)}

	app := google.NewClient(client, base, values[signin.FieldClientID], values[signin.FieldClientSecret])

	return app.Session(keeper, &token), nil
}

// signedOut marks a failure that signing in again fixes with [source.ErrSignIn], so the Sources
// view shows the source's sign-in status as it does a server's: a sign-in Google no longer
// accepts, or a credential missing from the secrets store.
//
// Parameters:
//   - err: the failure, or nil.
//
// Returns:
//   - error: err, wrapped with [source.ErrSignIn] when signing in again fixes it.
func signedOut(err error) error {
	if err == nil || errors.Is(err, source.ErrSignIn) {
		return err
	}

	if errors.Is(err, google.ErrSignedOut) || errors.Is(err, secrets.ErrNotFound) {
		return fmt.Errorf("%w: %w", source.ErrSignIn, err)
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
