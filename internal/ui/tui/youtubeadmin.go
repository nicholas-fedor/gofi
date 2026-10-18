// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/ytdlp"
	youtubedialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/youtube"
)

// youtubeAdder checks yt-dlp for the YouTube dialogs, finds the browsers their picker offers,
// adds the YouTube sources they ask for, signs in to a source's Google account again, and edits a
// source. It hands back the source the TUI lists, so it stays inside the package, and the tests
// fake it by hand.
type youtubeAdder interface {
	youtubedialog.Adder[Source]
	youtubedialog.Editor[Source]
}

// videoTools is what the account admin adds YouTube sources with.
type videoTools struct {
	// find looks for yt-dlp, as [ytdlp.FindRunner] does.
	find func() (*ytdlp.Runner, error)
	// probe finds yt-dlp and the JavaScript runtimes, as [ytdlp.Probe] does.
	probe func(ctx context.Context) ytdlp.Toolchain
	// paste takes the first YouTube source added while none plays links, or is nil.
	paste *linkHolder
	// poll is how often a Google sign-in checks for approval, or 0 for as often as Google asks.
	poll time.Duration
}

// The admin adds the YouTube sources the flow asks for.
var _ youtubeAdder = (*accountAdmin)(nil)

// AddYouTube adds a YouTube source that reads YouTube as an anonymous viewer, named YouTube or
// with the first number from two that no source has, and registers it.
//
// Parameters:
//   - ctx: bounds the writes.
//
// Returns:
//   - Source: the source the TUI lists.
//   - error: [ytdlp.ErrNoYtdlp], or the database failure.
func (a *accountAdmin) AddYouTube(ctx context.Context) (Source, error) {
	return a.keepYouTube(ctx, func(name string) (accounts.Account, error) {
		return youtube.AddAnonymous(ctx, a.db, name)
	})
}

// AddYouTubeCookies adds a YouTube source whose yt-dlp reads the user's YouTube session from a
// browser, and registers it. Only the browser and the profile are recorded.
//
// Parameters:
//   - ctx: bounds the writes.
//   - cookies: the browser and profile, from [browsers.NewCookies].
//
// Returns:
//   - Source: the source the TUI lists.
//   - error: [ytdlp.ErrNoYtdlp], or the database failure.
func (a *accountAdmin) AddYouTubeCookies(ctx context.Context, cookies browsers.Cookies) (Source, error) {
	return a.keepYouTube(ctx, func(name string) (accounts.Account, error) {
		return youtube.AddCookies(ctx, a.db, name, cookies)
	})
}

// AddYouTubeGoogle waits for the user to approve the Google sign-in, then adds the source of the
// account, whose client and refresh token go to the secrets store, with a browser's cookies
// beside it when cookies names one, and registers it. A cancel stops the wait but not the add
// that follows the approval.
//
// Parameters:
//   - ctx: bounds the wait.
//   - link: the sign-in.
//   - cookies: the browser and profile, from [browsers.NewCookies], or nil for none.
//
// Returns:
//   - Source: the source the TUI lists.
//   - error: the wait's failure, such as a sign-in the user refused or a code that expired, or
//     the secrets store or database failure.
func (a *accountAdmin) AddYouTubeGoogle(
	ctx context.Context, link *youtube.GoogleLink, cookies *browsers.Cookies,
) (Source, error) {
	err := link.Wait(ctx, a.videos.poll)
	if err != nil {
		return Source{}, err //nolint:wrapcheck // The dialog says what failed.
	}

	ctx, cancel := accounts.Finishing(ctx)
	defer cancel()

	creds, err := a.creds.Open(ctx)
	if err != nil {
		return Source{}, err
	}

	name, err := a.freeName(ctx, youtubeDisplay)
	if err != nil {
		return Source{}, err
	}

	added, err := link.Add(ctx, a.db, creds, name, cookies)
	if err != nil {
		return Source{}, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	return a.enlistYouTube(ctx, &added, creds), nil
}

// ProbeYouTube finds yt-dlp, the yt-dlp-ejs scripts it loads and the JavaScript runtimes on the
// PATH, for the status line of the add YouTube flow.
//
// Parameters:
//   - ctx: bounds the runs.
//
// Returns:
//   - ytdlp.Toolchain: what was found.
func (a *accountAdmin) ProbeYouTube(ctx context.Context) ytdlp.Toolchain {
	return a.videos.probe(ctx)
}

// RelinkYouTube waits for the user to approve the Google sign-in, then keeps the new sign-in for
// the source with key, which keeps its ID, its name and its songs in the queue, and builds and
// registers its source again in place of the old one.
//
// Parameters:
//   - ctx: bounds the wait.
//   - key: the source's key.
//   - link: the sign-in.
//
// Returns:
//   - Source: the source the TUI lists.
//   - error: the wait's failure, the secrets store failure, [accounts.ErrNoAccount], or the
//     relink's failure.
func (a *accountAdmin) RelinkYouTube(ctx context.Context, key string, link *youtube.GoogleLink) (Source, error) {
	err := link.Wait(ctx, a.videos.poll)
	if err != nil {
		return Source{}, err //nolint:wrapcheck // The dialog says what failed.
	}

	ctx, cancel := accounts.Finishing(ctx)
	defer cancel()

	creds, err := a.creds.Open(ctx)
	if err != nil {
		return Source{}, err
	}

	acct, err := a.find(ctx, key)
	if err != nil {
		return Source{}, err
	}

	stored, err := link.Relink(ctx, a.db, creds, &acct)
	if err != nil {
		return Source{}, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	return a.enlistYouTube(ctx, &stored, creds), nil
}

// StartYouTube starts a Google sign-in with the user's OAuth client once yt-dlp is found and the
// secrets store is open, so the user approves nothing gofi cannot play or keep.
//
// Parameters:
//   - ctx: bounds the calls.
//   - id: the OAuth client ID.
//   - secret: the OAuth client secret.
//
// Returns:
//   - *youtube.GoogleLink: the sign-in, with its code.
//   - error: [ytdlp.ErrNoYtdlp], the secrets store failure, or as [youtube.StartGoogle]
//     returns, such as for a client Google refuses.
func (a *accountAdmin) StartYouTube(ctx context.Context, id, secret secrets.Secret) (*youtube.GoogleLink, error) {
	_, err := a.videos.find()
	if err != nil {
		return nil, err
	}

	_, err = a.creds.Open(ctx)
	if err != nil {
		return nil, err
	}

	return youtube.StartGoogle(ctx, a.http, id, secret) //nolint:wrapcheck // The dialog says what failed.
}

// StartYouTubeAgain starts a new Google sign-in for the source with key, with the OAuth client
// the secrets store keeps for it.
//
// Parameters:
//   - ctx: bounds the reads and the call.
//   - key: the source's key.
//
// Returns:
//   - *youtube.GoogleLink: the sign-in, with its code.
//   - error: the secrets store failure, [accounts.ErrNoAccount], or as
//     [youtube.StartGoogleAgain] returns.
func (a *accountAdmin) StartYouTubeAgain(ctx context.Context, key string) (*youtube.GoogleLink, error) {
	creds, err := a.creds.Open(ctx)
	if err != nil {
		return nil, err
	}

	acct, err := a.find(ctx, key)
	if err != nil {
		return nil, err
	}

	return youtube.StartGoogleAgain(ctx, a.http, creds, &acct) //nolint:wrapcheck // The dialog says what failed.
}

// keepYouTube adds a YouTube source that keeps no credentials once yt-dlp is found, named
// YouTube or with the first number from two that no source has, and registers it.
//
// Parameters:
//   - ctx: bounds the writes.
//   - add: records the source under a name.
//
// Returns:
//   - Source: the source the TUI lists.
//   - error: [ytdlp.ErrNoYtdlp], or the database failure.
func (a *accountAdmin) keepYouTube(
	ctx context.Context, add func(name string) (accounts.Account, error),
) (Source, error) {
	_, err := a.videos.find()
	if err != nil {
		return Source{}, err
	}

	name, err := a.freeName(ctx, youtubeDisplay)
	if err != nil {
		return Source{}, err
	}

	added, err := add(name)
	if err != nil {
		return Source{}, err
	}

	return a.enlistYouTube(ctx, &added, nil), nil
}

// enlistYouTube builds the source of a YouTube account as startup does, registers it under the
// account's key when it built, in place of any source there, and lets it play links while no
// source does.
//
// Parameters:
//   - ctx: bounds a Google account's credential reads.
//   - acct: the account.
//   - creds: the secrets store, or nil for an account that keeps no credentials.
//
// Returns:
//   - Source: the source the TUI lists.
func (a *accountAdmin) enlistYouTube(ctx context.Context, acct *accounts.Account, creds secrets.Store) Source {
	runner, missing := a.videos.find()

	src := youtubeSource(ctx, acct, &youtubeKit{creds: creds, runner: runner, missing: missing, http: a.http})

	if yt, ok := src.Searcher.(*youtube.Source); ok {
		a.registry.Register(src.Key, yt)
		a.videos.paste.offer(yt)
	}

	return src
}
