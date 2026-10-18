// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
)

// EditYouTube edits a YouTube source in place, keeping its key: it checks the new name, records
// the new sign-in through [youtube.Update], which turns the browser's cookies on, off or to
// another browser and the Google account on or off, keeping its credentials while it is off, so
// turning it on again uses them with no new sign-in, renames the source when the name changed,
// and builds and registers its source again. The secrets store opens only for a source that
// uses its Google account after the edit, whose source reads the credentials.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the source's key.
//   - name: the new name, or the current one.
//   - login: the new sign-in, whose Google is set to use the Google account the source keeps.
//
// Returns:
//   - Source: the source the TUI lists.
//   - error: the secrets store failure, [accounts.ErrNoAccount], a name [accounts.CheckRename]
//     refuses, [youtube.ErrGoogleLink] for a Google account the source keeps no sign-in for, or
//     the update's or the rename's failure.
func (a *accountAdmin) EditYouTube(ctx context.Context, key, name string, login youtube.Login) (Source, error) {
	var (
		creds secrets.Store
		err   error
	)

	if login.Google {
		creds, err = a.creds.Open(ctx)
		if err != nil {
			return Source{}, err
		}
	}

	edited, err := a.editAccount(ctx, key, name, creds,
		func(_ secrets.Store, acct *accounts.Account) (accounts.Account, error) {
			return youtube.Update(ctx, a.db, acct, login)
		})
	if err != nil {
		return Source{}, err
	}

	return a.enlistYouTube(ctx, &edited, creds), nil
}

// YouTubeClient reads the OAuth client ID a YouTube source keeps, for the Edit dialog to show in
// its Client ID field, while the client secret stays in the store.
//
// Parameters:
//   - ctx: bounds the read.
//   - key: the source's key.
//
// Returns:
//   - secrets.Secret: the client ID.
//   - error: the secrets store failure, [accounts.ErrNoAccount], or [secrets.ErrNotFound].
func (a *accountAdmin) YouTubeClient(ctx context.Context, key string) (secrets.Secret, error) {
	acct, err := a.find(ctx, key)
	if err != nil {
		return secrets.Secret{}, err
	}

	creds, err := a.creds.Open(ctx)
	if err != nil {
		return secrets.Secret{}, err
	}

	id, err := creds.Get(ctx, secrets.Item(acct.ID, youtube.FieldClientID))
	if err != nil {
		return secrets.Secret{}, fmt.Errorf("read the OAuth client of %s: %w", acct.Name, err)
	}

	return id, nil
}

// EditYouTubeGoogle waits for the user to approve the Google sign-in, then keeps the new sign-in
// for the source with key through [youtube.GoogleLink.RelinkWith], with cookies beside it or
// none, renames the source when the name changed, and builds and registers its source again. A
// cancel stops the wait but not the edit that follows the approval.
//
// Parameters:
//   - ctx: bounds the wait.
//   - key: the source's key.
//   - name: the new name, or the current one.
//   - link: the sign-in.
//   - cookies: the browser and profile, from [browsers.NewCookies], or nil for none.
//
// Returns:
//   - Source: the source the TUI lists.
//   - error: the wait's failure, the secrets store failure, [accounts.ErrNoAccount], a name
//     [accounts.CheckRename] refuses, or the sign-in's or the rename's failure.
func (a *accountAdmin) EditYouTubeGoogle(
	ctx context.Context, key, name string, link *youtube.GoogleLink, cookies *browsers.Cookies,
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

	edited, err := a.editAccount(ctx, key, name, creds,
		func(creds secrets.Store, acct *accounts.Account) (accounts.Account, error) {
			return link.RelinkWith(ctx, a.db, creds, acct, cookies)
		})
	if err != nil {
		return Source{}, err
	}

	return a.enlistYouTube(ctx, &edited, creds), nil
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
func (*accountAdmin) FoundBrowsers(ctx context.Context) ([]browsers.Found, error) {
	return browsers.Find(ctx) //nolint:wrapcheck // youtube errors already say what failed.
}
