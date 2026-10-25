// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/ytdlp"
)

// Manager checks yt-dlp for the running gofi, finds the browsers whose cookies yt-dlp reads,
// adds the YouTube sources, signs in to a source's Google account again, and edits a source,
// through the manager of its sources.
type Manager struct {
	// accounts finds, names, stores and registers the sources.
	accounts *accounts.Manager
	// find looks for yt-dlp, as [ytdlp.FindRunner] does.
	find func() (*ytdlp.Runner, error)
	// probe finds yt-dlp and the JavaScript runtimes, as [ytdlp.Probe] does.
	probe func(ctx context.Context) ytdlp.Toolchain
	// links takes the first source added while none plays links.
	links *LinkHolder
	// ends are where the sources and their sign-ins reach Google and the media.
	ends Endpoints
	// poll is how often a Google sign-in checks for approval, or 0 for as often as Google asks.
	poll time.Duration
}

// ManagerOptions is what [NewManager] builds the manager with.
type ManagerOptions struct {
	// Find looks for yt-dlp, as [ytdlp.FindRunner] does.
	Find func() (*ytdlp.Runner, error)
	// Probe finds yt-dlp and the JavaScript runtimes, as [ytdlp.Probe] does.
	Probe func(ctx context.Context) ytdlp.Toolchain
	// Links takes the first source added while none plays links.
	Links *LinkHolder
	// Endpoints are where the sources and their sign-ins reach Google and the media, the zero
	// Endpoints for their own.
	Endpoints Endpoints
	// Poll is how often a Google sign-in checks for approval, or 0 for as often as Google asks.
	Poll time.Duration
}

// NewManager returns the manager of the YouTube sources.
//
// Parameters:
//   - accts: the manager of the running gofi's sources.
//   - opts: how to find and check yt-dlp, the holder of the source that plays links, and how
//     often a Google sign-in checks for approval.
//
// Returns:
//   - *Manager: the manager.
func NewManager(accts *accounts.Manager, opts *ManagerOptions) *Manager {
	return &Manager{
		accounts: accts, find: opts.Find, probe: opts.Probe, links: opts.Links, poll: opts.Poll, ends: opts.Endpoints,
	}
}

// AddYouTube adds a YouTube source that reads YouTube as an anonymous viewer, named YouTube or
// with the first number from two that no source has, and registers it.
//
// Parameters:
//   - ctx: bounds the writes.
//
// Returns:
//   - Connection: the new source's connection.
//   - error: [ytdlp.ErrNoYtdlp], or the database failure.
func (m *Manager) AddYouTube(ctx context.Context) (Connection, error) {
	return m.keep(ctx, func(name string) (accounts.Account, error) {
		return AddAnonymous(ctx, m.accounts.DB(), name)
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
//   - Connection: the new source's connection.
//   - error: [ytdlp.ErrNoYtdlp], or the database failure.
func (m *Manager) AddYouTubeCookies(ctx context.Context, cookies browsers.Cookies) (Connection, error) {
	return m.keep(ctx, func(name string) (accounts.Account, error) {
		return AddCookies(ctx, m.accounts.DB(), name, cookies)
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
//   - Connection: the new source's connection.
//   - error: the wait's failure, such as a sign-in the user refused or a code that expired, or
//     the secrets store or database failure.
func (m *Manager) AddYouTubeGoogle(
	ctx context.Context, link *GoogleLink, cookies *browsers.Cookies,
) (Connection, error) {
	err := link.Wait(ctx, m.poll)
	if err != nil {
		return Connection{}, err
	}

	ctx, cancel := accounts.Finishing(ctx)
	defer cancel()

	creds, err := m.accounts.OpenSecrets(ctx)
	if err != nil {
		return Connection{}, err
	}

	name, err := m.accounts.FreeName(ctx, Name)
	if err != nil {
		return Connection{}, err
	}

	added, err := link.Add(ctx, m.accounts.DB(), creds, name, cookies)
	if err != nil {
		return Connection{}, err
	}

	return m.enlist(ctx, &added, creds), nil
}

// FoundBrowsers lists the browsers yt-dlp reads cookies from, with their profiles on this
// computer, through [browsers.Find], for the browser picker of the YouTube dialogs.
//
// Parameters:
//   - ctx: stops the search between browsers.
//
// Returns:
//   - []browsers.Found: the browsers, the ones found first.
//   - error: the cause of ctx when it ended.
func (*Manager) FoundBrowsers(ctx context.Context) ([]browsers.Found, error) {
	return browsers.Find(ctx) //nolint:wrapcheck // browsers errors already say what failed.
}

// ProbeYouTube finds yt-dlp, the yt-dlp-ejs scripts it loads and the JavaScript runtimes on the
// PATH, for the status line of the add YouTube flow.
//
// Parameters:
//   - ctx: bounds the runs.
//
// Returns:
//   - ytdlp.Toolchain: what was found.
func (m *Manager) ProbeYouTube(ctx context.Context) ytdlp.Toolchain {
	return m.probe(ctx)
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
//   - Connection: the source's new connection.
//   - error: the wait's failure, the secrets store failure, [accounts.ErrNoAccount], or the
//     relink's failure.
func (m *Manager) RelinkYouTube(ctx context.Context, key string, link *GoogleLink) (Connection, error) {
	err := link.Wait(ctx, m.poll)
	if err != nil {
		return Connection{}, err
	}

	ctx, cancel := accounts.Finishing(ctx)
	defer cancel()

	creds, err := m.accounts.OpenSecrets(ctx)
	if err != nil {
		return Connection{}, err
	}

	acct, err := m.accounts.ByKey(ctx, key)
	if err != nil {
		return Connection{}, err
	}

	stored, err := link.Relink(ctx, m.accounts.DB(), creds, &acct)
	if err != nil {
		return Connection{}, err
	}

	return m.enlist(ctx, &stored, creds), nil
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
//   - *GoogleLink: the sign-in, with its code.
//   - error: [ytdlp.ErrNoYtdlp], the secrets store failure, or as [StartGoogle] returns, such as
//     for a client Google refuses.
func (m *Manager) StartYouTube(ctx context.Context, id, secret secrets.Secret) (*GoogleLink, error) {
	_, err := m.find()
	if err != nil {
		return nil, err
	}

	_, err = m.accounts.OpenSecrets(ctx)
	if err != nil {
		return nil, err
	}

	return StartGoogle(ctx, m.accounts.Client(), m.ends.Google, id, secret)
}

// StartYouTubeAgain starts a new Google sign-in for the source with key, with the OAuth client
// the secrets store keeps for it.
//
// Parameters:
//   - ctx: bounds the reads and the call.
//   - key: the source's key.
//
// Returns:
//   - *GoogleLink: the sign-in, with its code.
//   - error: the secrets store failure, [accounts.ErrNoAccount], or as [StartGoogleAgain]
//     returns.
func (m *Manager) StartYouTubeAgain(ctx context.Context, key string) (*GoogleLink, error) {
	creds, err := m.accounts.OpenSecrets(ctx)
	if err != nil {
		return nil, err
	}

	acct, err := m.accounts.ByKey(ctx, key)
	if err != nil {
		return nil, err
	}

	return StartGoogleAgain(ctx, m.accounts.Client(), m.ends.Google, creds, &acct)
}

// enlist builds the source of a YouTube account as startup does, registers it under the
// account's key when it built, in place of any source there, and lets it play links while no
// source does.
//
// Parameters:
//   - ctx: bounds a Google account's credential reads.
//   - acct: the account.
//   - creds: the secrets store, or nil for an account that keeps no credentials.
//
// Returns:
//   - Connection: the account's connection.
func (m *Manager) enlist(ctx context.Context, acct *accounts.Account, creds secrets.Store) Connection {
	runner, missing := m.find()
	tools := kit{creds: creds, runner: runner, missing: missing, http: m.accounts.Client(), ends: m.ends}

	return enlist(ctx, acct, &tools, m.accounts, m.links)
}

// keep adds a YouTube source that keeps no credentials once yt-dlp is found, named YouTube or
// with the first number from two that no source has, and registers it.
//
// Parameters:
//   - ctx: bounds the writes.
//   - add: records the source under a name.
//
// Returns:
//   - Connection: the new source's connection.
//   - error: [ytdlp.ErrNoYtdlp], or the database failure.
func (m *Manager) keep(ctx context.Context, add func(name string) (accounts.Account, error)) (Connection, error) {
	_, err := m.find()
	if err != nil {
		return Connection{}, err
	}

	name, err := m.accounts.FreeName(ctx, Name)
	if err != nil {
		return Connection{}, err
	}

	added, err := add(name)
	if err != nil {
		return Connection{}, err
	}

	return m.enlist(ctx, &added, nil), nil
}
