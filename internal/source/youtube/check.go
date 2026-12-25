// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/resolve"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"
)

// checked is what a check of a source that works found.
type checked struct {
	// ways is how each way to find a video's audio ended, of which at least one works.
	ways resolve.Checked
	// listed is the end of the summary, with the login and the playlists, or "" without an account.
	listed string
}

// summaryJoin joins the parts of a check's summary.
const summaryJoin = ", "

// Check builds the source of a YouTube account and checks that it finds a video's audio through
// YouTube itself or yt-dlp, and with an account, that the account's playlists list. It takes about
// ten seconds with yt-dlp.
//
// Parameters:
//   - ctx: bounds the calls.
//   - acct: the account.
//   - creds: the secrets store with a Google account's sign-in, or nil.
//   - client: sends the calls.
//
// Returns:
//   - signin.Result: the summary, such as yt-dlp 2026.08.19, cookies from Firefox, 14 playlists.
//   - error: the check's failure. It matches [source.ErrSignIn] when signing in again fixes it, and
//     [toolchain.ErrNoYtdlp] for a source that needs yt-dlp.
func (k Kind) Check(
	ctx context.Context, acct *accounts.Account, _ map[string]secrets.Secret, creds secrets.Store,
	client *http.Client,
) (signin.Result, error) {
	src, err := connect(ctx, creds, acct, k.Ytdlp, client, k.Ends)
	if err != nil {
		return signin.Result{}, err
	}

	var (
		wg      sync.WaitGroup
		version string
	)

	//nolint:errcheck // A yt-dlp that does not run fails the check of the source too, which says why.
	wg.Go(func() { version, _ = src.runner.Version(ctx) })

	found, err := src.verify(ctx)

	wg.Wait()

	if err != nil {
		return signin.Result{}, err
	}

	return signin.Result{
		Secrets: nil, Extra: acct.Extra, Name: name, URL: acct.URL, User: acct.User, Software: "",
		Summary: found.summary(version), Albums: signin.UnknownCount,
	}, nil
}

// limits returns why the source works only in part.
//
// Returns:
//   - error: the failure of the way that does not work, or nil. A yt-dlp that is not installed is no limit,
//     since gofi shows that itself.
func (c checked) limits() error {
	switch {
	case c.ways.Asked != nil:
		return c.ways.Asked
	case errors.Is(c.ways.Run, toolchain.ErrNoYtdlp):
		return nil
	default:
		return c.ways.Run
	}
}

// summary describes the source.
//
// Parameters:
//   - version: yt-dlp's version, or "" when unknown.
//
// Returns:
//   - string: such as yt-dlp 2026.08.19, cookies from Firefox, 14 playlists.
func (c checked) summary(version string) string {
	text := describeYtdlp(version, c.ways.Run) + c.listed
	if c.ways.Asked != nil {
		return "only through " + text
	}

	return text
}

// verify checks that the source finds a video's audio through YouTube itself or yt-dlp, and with an
// account, that the account's playlists list. The parts run at once.
//
// A source that reads browser cookies fails when yt-dlp does, since it lists through yt-dlp alone. Any
// other source works as long as one of the two ways does.
//
// Parameters:
//   - ctx: bounds the requests and the runs.
//
// Returns:
//   - checked: how each way ended and what the account lists.
//   - error: the reason neither way works, yt-dlp's failure for a source with browser cookies, or the
//     listing's failure, which matches [source.ErrSignIn] when signing in again fixes it.
func (s *service) verify(ctx context.Context) (checked, error) {
	var (
		wg      sync.WaitGroup
		ways    resolve.Checked
		listed  string
		listErr error
	)

	wg.Go(func() { ways = s.resolver.Check(ctx) })

	if !s.login.Anonymous() {
		wg.Go(func() { listed, listErr = s.checkLists(ctx) })
	}

	wg.Wait()

	switch {
	case ways.Run != nil && s.login.NeedsYtdlp():
		return checked{}, ways.Run
	case ways.Run != nil && ways.Asked != nil:
		return checked{}, ytdlp.Reason(ways.Asked, ways.Run) //nolint:wrapcheck // Both failures name the video.
	case listErr != nil:
		return checked{}, listErr
	default:
		return checked{ways: ways, listed: listed}, nil
	}
}

// answers checks that the source answers, as gofi starts. It runs yt-dlp only for a listing with the
// browser cookies and for a video YouTube refuses gofi itself.
//
// It lists the account's playlists again and keeps them, which the Playlists view then shows.
//
// Parameters:
//   - ctx: bounds the requests and the runs.
//
// Returns:
//   - error: the failure to play a video, [toolchain.ErrNoYtdlp] for a source with browser cookies on a
//     computer without yt-dlp, or the listing's failure, which matches [source.ErrSignIn] when signing
//     in again fixes it.
func (s *service) answers(ctx context.Context) error {
	if s.login.NeedsYtdlp() {
		// A Google account beside the cookies lists without yt-dlp, so its listing would not tell.
		_, err := s.runner.Path()
		if err != nil {
			return err //nolint:wrapcheck // The error names yt-dlp.
		}
	}

	var (
		wg               sync.WaitGroup
		playErr, listErr error
	)

	wg.Go(func() { playErr = s.resolver.Answers(ctx) })

	if !s.login.Anonymous() {
		wg.Go(func() { _, listErr = s.library.Renew(ctx, s.listing) })
	}

	wg.Wait()

	if listErr != nil {
		// The listing's failure tells of an account to sign in to again.
		return listErr //nolint:wrapcheck // The listing's own failure says what failed.
	}

	return playErr //nolint:wrapcheck // The error names the video.
}

// checkLists lists the account's playlists for the summary of a check.
//
// Parameters:
//   - ctx: bounds the listing.
//
// Returns:
//   - string: the login and the playlists as the end of a summary, such as
//     ", cookies from Firefox, 14 playlists".
//   - error: the listing's failure.
func (s *service) checkLists(ctx context.Context) (string, error) {
	listed, err := s.library.Load(ctx, s.listing)
	if err != nil {
		return "", err //nolint:wrapcheck // The listing's own failure says what failed.
	}

	login := s.login
	if s.session != nil {
		// The user may have renamed the channel since the sign-in.
		login.Channel = listed.channel
	}

	return summaryJoin + login.Summary() + summaryJoin + format.Plural(len(listed.playlists), "playlist"), nil
}

// describeYtdlp describes yt-dlp in the summary of a sign-in or a check.
//
// Parameters:
//   - version: its version, or "" when unknown.
//   - err: why it does not work, or nil.
//
// Returns:
//   - string: such as yt-dlp 2026.08.19, no yt-dlp, or yt-dlp 2026.08.19 failed and why.
func describeYtdlp(version string, err error) string {
	named := strings.TrimSpace(ytdlp.Program + " " + version)

	switch {
	case err == nil:
		return named
	case errors.Is(err, toolchain.ErrNoYtdlp):
		return "no " + ytdlp.Program
	default:
		return named + " failed: " + err.Error()
	}
}
