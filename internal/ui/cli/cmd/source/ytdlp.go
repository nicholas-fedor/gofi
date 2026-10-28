// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/nicholas-fedor/gofi/internal/e2eenv"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
	sourceflags "github.com/nicholas-fedor/gofi/internal/ui/cli/flags/source"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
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

// youTubeName is the name source add youtube gives the source when the user names none: its kind
// as the copy writes it, as the TUI names a server by its kind, such as Navidrome.
const youTubeName = "YouTube"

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

// prepareYouTube readies the add of a YouTube source before anything is asked: it reads the
// browser and profile --cookies-from-browser names, and checks that yt-dlp runs.
//
// Parameters:
//   - ctx: bounds the check.
//   - name: the source's name, for the failures.
//   - af: the flags.
//   - values: the text fields, which take the browser and the profile.
//   - opts: finds yt-dlp.
//
// Returns:
//   - string: yt-dlp's version, for the result.
//   - error: [browsers.ErrUnknown] or [browsers.ErrBadProfile], [ytdlp.ErrNoYtdlp], or the
//     check's failure, each with the source's name.
func prepareYouTube(
	ctx context.Context, name string, af *sourceflags.AddFlags, values map[string]string, opts *options,
) (string, error) {
	if af.Cookies != "" {
		cookies, err := browsers.ParseCookies(af.Cookies)
		if err != nil {
			return "", fmt.Errorf("add %s: %w", name, err)
		}

		values[youtube.FieldBrowser], values[youtube.FieldProfile] = cookies.Browser, cookies.Profile
	}

	version, err := ytdlpVersion(ctx, opts)
	if err != nil {
		return "", fmt.Errorf("add %s: %w", name, err)
	}

	return version, nil
}

// addedYouTube reports a YouTube source added, which plays through yt-dlp and shows in gofi from
// its next start, with how it reaches the account.
//
// Parameters:
//   - out: where the report goes.
//   - added: the source added, whose note is yt-dlp's version.
//
// Returns:
//   - error: the source's sign-in gofi cannot read, or the write failure.
func addedYouTube(out io.Writer, added *addedSource) error {
	login, err := youtube.LoginOf(added.account)
	if err != nil {
		return fmt.Errorf("add %s: %w", added.name, err)
	}

	switch {
	case login.Google:
		return output.Line(out, "Added %s (%s), which plays YouTube through yt-dlp %s. It shows in gofi from its "+
			"next start.\n", added.name, login.Summary(), added.note)
	case login.Cookies != nil:
		return output.Line(out, "Added %s, which plays YouTube through yt-dlp %s with cookies from %s. It shows "+
			"in gofi from its next start.\n", added.name, added.note, browsers.Title(login.Cookies.Browser))
	default:
		return output.Line(out, "Added %s, which plays YouTube through yt-dlp %s. It shows in gofi from its next "+
			"start.\n", added.name, added.note)
	}
}
