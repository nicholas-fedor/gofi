// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
)

// EditYouTube edits a YouTube source in place, keeping its key: it checks the new name, switches
// the source to no account or to a browser's cookies through [youtube.Update], which deletes a
// Google account's credentials, or keeps the Google account it signs in to, renames it when the
// name changed, and builds and registers its source again. The secrets store opens only for a
// source that keeps credentials before or after.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the source's key.
//   - name: the new name, or the current one.
//   - login: the new sign-in, or [youtube.ModeGoogle] for the Google account the source keeps.
//
// Returns:
//   - Source: the source the TUI lists.
//   - error: the secrets store failure, [accounts.ErrNoAccount], a name [accounts.CheckRename]
//     refuses, [youtube.ErrGoogleLink] for a source that does not sign in to Google yet, or the
//     update's or the rename's failure.
func (a *accountAdmin) EditYouTube(ctx context.Context, key, name string, login youtube.Login) (Source, error) {
	acct, err := a.find(ctx, key)
	if err != nil {
		return Source{}, err
	}

	was, err := youtube.LoginOf(&acct)
	if err != nil {
		return Source{}, err //nolint:wrapcheck // youtube errors already say what failed.
	}

	var creds secrets.Store

	if len(acct.Fields) > 0 || was.Mode == youtube.ModeGoogle {
		creds, err = a.creds.get(ctx)
		if err != nil {
			return Source{}, err
		}
	}

	edited, err := a.editAccount(ctx, key, name, creds,
		func(creds secrets.Store, acct *accounts.Account) (accounts.Account, error) {
			if login.Mode != youtube.ModeGoogle {
				return youtube.Update(ctx, a.db, creds, acct, login)
			}

			if was.Mode != youtube.ModeGoogle {
				return accounts.Account{}, youtube.ErrGoogleLink
			}

			return *acct, nil
		})
	if err != nil {
		return Source{}, err
	}

	if len(edited.Fields) == 0 {
		creds = nil
	}

	return a.enlistYouTube(ctx, &edited, creds), nil
}

// EditYouTubeGoogle waits for the user to approve the Google sign-in, then keeps the new sign-in
// for the source with key, renames it when the name changed, and builds and registers its source
// again. A cancel stops the wait but not the edit that follows the approval.
//
// Parameters:
//   - ctx: bounds the wait.
//   - key: the source's key.
//   - name: the new name, or the current one.
//   - link: the sign-in.
//
// Returns:
//   - Source: the source the TUI lists.
//   - error: the wait's failure, the secrets store failure, [accounts.ErrNoAccount], a name
//     [accounts.CheckRename] refuses, or the sign-in's or the rename's failure.
func (a *accountAdmin) EditYouTubeGoogle(
	ctx context.Context, key, name string, link *youtube.GoogleLink,
) (Source, error) {
	err := link.Wait(ctx, a.videos.poll)
	if err != nil {
		return Source{}, err //nolint:wrapcheck // The dialog says what failed.
	}

	ctx, cancel := finishing(ctx)
	defer cancel()

	creds, err := a.creds.get(ctx)
	if err != nil {
		return Source{}, err
	}

	edited, err := a.editAccount(ctx, key, name, creds,
		func(creds secrets.Store, acct *accounts.Account) (accounts.Account, error) {
			return link.Relink(ctx, a.db, creds, acct)
		})
	if err != nil {
		return Source{}, err
	}

	return a.enlistYouTube(ctx, &edited, creds), nil
}

// FoundBrowsers lists the browsers yt-dlp reads cookies from, with their profiles on this
// computer, through [youtube.FoundBrowsers], for the browser picker of the YouTube dialogs.
//
// Parameters:
//   - ctx: stops the search between browsers.
//
// Returns:
//   - []youtube.FoundBrowser: the browsers, the ones found first.
//   - error: the cause of ctx when it ended.
func (*accountAdmin) FoundBrowsers(ctx context.Context) ([]youtube.FoundBrowser, error) {
	return youtube.FoundBrowsers(ctx) //nolint:wrapcheck // youtube errors already say what failed.
}
