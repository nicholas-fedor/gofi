// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"
	"fmt"
	"io"

	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"

	"github.com/nicholas-fedor/gofi/internal/source/kinds/youtube/browsers"
	sourceflags "github.com/nicholas-fedor/gofi/internal/ui/cli/flags/source"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
)

// youTubeName is the name source add youtube gives the source when the user names none. It is
// the kind as the copy writes it, as the TUI names a server by its kind, such as Navidrome.
const youTubeName = "YouTube"

// ytdlpVersion finds yt-dlp and asks it for its version.
//
// Parameters:
//   - ctx: bounds the run.
//   - opts: finds yt-dlp.
//
// Returns:
//   - string: the version.
//   - error: [youtubekind.ErrNoYtdlp] with what to do, or the run's failure.
func ytdlpVersion(ctx context.Context, opts *options) (string, error) {
	version, err := opts.Ytdlp(ctx)

	switch {
	case errors.Is(err, youtubekind.ErrNoYtdlp):
		return "", fmt.Errorf("%w (install yt-dlp, then try again)", err)
	case err != nil:
		return "", fmt.Errorf("check yt-dlp: %w", err)
	default:
		return version, nil
	}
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
//   - error: [browsers.ErrUnknown] or [browsers.ErrBadProfile], [youtubekind.ErrNoYtdlp], or the
//     check's failure, each with the source's name.
func prepareYouTube(
	ctx context.Context, name string, af *sourceflags.AddFlags, values map[string]string, opts *options,
) (string, error) {
	if af.Cookies != "" {
		cookies, err := browsers.ParseCookies(af.Cookies)
		if err != nil {
			return "", fmt.Errorf("add %s: %w", name, err)
		}

		values[youtubekind.FieldBrowser], values[youtubekind.FieldProfile] = cookies.Browser, cookies.Profile
	}

	version, err := ytdlpVersion(ctx, opts)
	if err != nil {
		return "", fmt.Errorf("add %s: %w", name, err)
	}

	return version, nil
}

// addedYouTube reports a YouTube source added, with how it reaches the account. The source plays
// through yt-dlp and shows in gofi from its next start.
//
// Parameters:
//   - out: where the report goes.
//   - added: the source added, whose note is yt-dlp's version.
//
// Returns:
//   - error: the source's sign-in gofi cannot read, or the write failure.
func addedYouTube(out io.Writer, added *addedSource) error {
	login, err := youtubekind.LoginOf(added.account)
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
