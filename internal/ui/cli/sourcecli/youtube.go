// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
)

// Ytdlp is the yt-dlp a YouTube source runs, as the source commands check it.
type Ytdlp interface {
	// Version asks yt-dlp for its version.
	Version(ctx context.Context) (string, error)
}

// YouTubeName is the name source add youtube gives the source when the user names none.
const YouTubeName = "youtube"

// ErrAddYouTubeWhileRunning is returned by source add youtube while gofi runs, which shows a
// new source from its next start.
var ErrAddYouTubeWhileRunning = errors.New("already running: quit it first, then add YouTube")

// FindYtdlp looks for yt-dlp on the PATH, as [youtube.FindRunner] does.
//
// Returns:
//   - Ytdlp: the yt-dlp found.
//   - error: [youtube.ErrNoYtdlp] when yt-dlp is not on the PATH.
//
//nolint:ireturn,iface // The commands check yt-dlp through the interface, which tests replace.
func FindYtdlp() (Ytdlp, error) {
	runner, err := youtube.FindRunner()
	if err != nil {
		return nil, err //nolint:wrapcheck // The error says yt-dlp is not installed.
	}

	return runner, nil
}

// AddYouTube turns YouTube on: it checks that yt-dlp runs, then records a YouTube source,
// which gofi registers from its next start. The source keeps no credentials, so the secrets
// store is never opened.
//
// Parameters:
//   - ctx: bounds the check and the database call.
//   - out: where the result is reported.
//   - sess: the session, which holds the instance lock.
//   - name: the source's name, or "" for [YouTubeName].
//   - opts: finds yt-dlp.
//
// Returns:
//   - error: [accounts.ErrBadName], [accounts.ErrExists], [youtube.ErrNoYtdlp], the check's
//     failure, or the database failure.
func AddYouTube(ctx context.Context, out io.Writer, sess *session.Session, name string, opts *Options) error {
	if name == "" {
		name = YouTubeName
	}

	err := accounts.CheckName(name)
	if err != nil {
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}

	version, err := ytdlpVersion(ctx, opts)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	acct := accounts.Account{
		Added: time.Time{}, Kind: accounts.KindYouTube, Name: name, URL: youtube.Home, User: "", Server: "",
		Extra: nil, Fields: nil, ID: 0, InSearch: true,
	}

	// With no credential fields, accounts.Add never reaches the secrets store.
	_, err = accounts.Add(ctx, sess.Store, nil, &acct, nil)
	if err != nil {
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}

	return write(out, "Added %s, which plays YouTube through yt-dlp %s. It shows in gofi from its next start.\n",
		name, version)
}

// testYouTube checks a YouTube source: yt-dlp runs.
//
// Parameters:
//   - ctx: bounds the check.
//   - out: where the result is reported.
//   - acct: the source.
//   - opts: finds yt-dlp.
//
// Returns:
//   - error: [youtube.ErrNoYtdlp], or the check's failure.
func testYouTube(ctx context.Context, out io.Writer, acct *accounts.Account, opts *Options) error {
	version, err := ytdlpVersion(ctx, opts)
	if err != nil {
		return fmt.Errorf("test %s: %w", acct.Name, err)
	}

	return write(out, "%s works (yt-dlp %s).\n", acct.Name, version)
}

// ytdlpVersion finds yt-dlp and asks it for its version.
//
// Parameters:
//   - ctx: bounds the run.
//   - opts: finds yt-dlp.
//
// Returns:
//   - string: the version.
//   - error: [youtube.ErrNoYtdlp] with what to do, or the run's failure.
func ytdlpVersion(ctx context.Context, opts *Options) (string, error) {
	ytdlp, err := opts.Ytdlp()
	if err != nil {
		return "", fmt.Errorf("%w (install yt-dlp, then try again)", err)
	}

	version, err := ytdlp.Version(ctx)
	if err != nil {
		return "", fmt.Errorf("check yt-dlp: %w", err)
	}

	return version, nil
}
