// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/nicholas-fedor/gofi/internal/e2eenv"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// Ytdlp is the yt-dlp a YouTube source runs, as the source commands check it.
type Ytdlp interface {
	// Version asks yt-dlp for its version.
	Version(ctx context.Context) (string, error)
}

// YouTube is a YouTube source, as source test checks it.
type YouTube interface {
	// Describe checks yt-dlp, and with an account, lists the account's playlists.
	Describe(ctx context.Context) (string, error)
}

// youTubeLogin is how source add youtube reaches the user's account: with no account, through a
// browser's cookies, through a Google account, or through both.
type youTubeLogin struct {
	// Cookies is the browser, and the profile, whose YouTube session yt-dlp reads, written as
	// BROWSER[:PROFILE], or "".
	Cookies string
	// Poll is how often the Google sign-in checks for approval, or 0 for as often as Google asks.
	Poll time.Duration
	// Wait is how long the Google sign-in waits for approval, or 0 until its code expires.
	Wait time.Duration
	// Google signs in to a Google account through the user's own OAuth client.
	Google bool
}

// findYtdlp looks for yt-dlp on the PATH, as [ytdlp.FindRunner] does.
//
// Returns:
//   - Ytdlp: the yt-dlp found.
//   - error: [ytdlp.ErrNoYtdlp] when yt-dlp is not on the PATH.
//
//nolint:ireturn,iface // The commands check yt-dlp through the interface, which tests replace.
func findYtdlp() (Ytdlp, error) {
	runner, err := ytdlp.FindRunner()
	if err != nil {
		return nil, err //nolint:wrapcheck // The error says yt-dlp is not installed.
	}

	return runner, nil
}

// connectYouTube returns a function that builds the source of a YouTube account, as
// [youtube.Connect] does, through the yt-dlp on the PATH.
//
// Parameters:
//   - client: the HTTP client a Google account's library is read over.
//   - ends: where the source reaches Google and the media.
//
// Returns:
//   - func(context.Context, secrets.Store, *accounts.Account) (YouTube, error): builds the
//     source, failing with [ytdlp.ErrNoYtdlp] when yt-dlp is not installed.
func connectYouTube(
	client *http.Client, ends youtube.Endpoints,
) func(ctx context.Context, creds secrets.Store, acct *accounts.Account) (YouTube, error) {
	return func(ctx context.Context, creds secrets.Store, acct *accounts.Account) (YouTube, error) {
		runner, err := ytdlp.FindRunner()
		if err != nil {
			return nil, fmt.Errorf("%w (install yt-dlp, then try again)", err)
		}

		return youtube.Connect(ctx, creds, acct, runner, client, ends)
	}
}

// ytdlpVersion finds yt-dlp and asks it for its version.
//
// Parameters:
//   - ctx: bounds the run.
//   - opts: finds yt-dlp.
//
// Returns:
//   - string: the version.
//   - error: [ytdlp.ErrNoYtdlp] with what to do, or the run's failure.
func ytdlpVersion(ctx context.Context, opts *options) (string, error) {
	runner, err := opts.Ytdlp()
	if err != nil {
		return "", fmt.Errorf("%w (install yt-dlp, then try again)", err)
	}

	version, err := runner.Version(ctx)
	if err != nil {
		return "", fmt.Errorf("check yt-dlp: %w", err)
	}

	return version, nil
}

// youtubeEndpoints returns where the YouTube sources the commands build reach Google and the
// media: the fakes of a gofi built for the end-to-end tests, or the services' own.
//
// Parameters:
//   - over: the end-to-end overrides.
//
// Returns:
//   - youtube.Endpoints: the endpoints.
func youtubeEndpoints(over e2eenv.Overrides) youtube.Endpoints {
	return youtube.Endpoints{Google: over.Google, LoopbackMedia: over.LoopbackMedia}
}

// youtubeKind returns the YouTube kind the commands sign in with: it finds yt-dlp as opts does,
// for a sign-in that only checks yt-dlp is there, and reaches Google where opts says. The
// commands build sources through opts.YouTube, never through the kind.
//
// Parameters:
//   - opts: finds yt-dlp, and the end-to-end tests' addresses.
//   - poll: how often a Google sign-in checks for approval, or 0 for as often as Google asks.
//
// Returns:
//   - youtube.Kind: the kind.
func youtubeKind(opts *options, poll time.Duration) youtube.Kind {
	return youtube.Kind{
		Find: func() (*ytdlp.Runner, error) {
			_, err := opts.Ytdlp()

			return nil, err
		},
		Links: nil, Ends: youtubeEndpoints(opts.Overrides), Poll: poll,
	}
}
