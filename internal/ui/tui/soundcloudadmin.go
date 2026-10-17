// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
)

// soundcloudAdder starts the sign-ins the Add SoundCloud dialog asks for, adds the SoundCloud
// sources they approve, signs in to a source again, and renames one. Its calls run outside the
// update loop. The app's client ID and secret and the account's refresh token go only to the
// secrets store. It hands back the source the TUI lists, so it stays inside the package, and the
// tests fake it by hand.
type soundcloudAdder interface {
	// StartSoundCloud starts a sign-in with the user's app, listening for the browser.
	StartSoundCloud(ctx context.Context, id, secret secrets.Secret) (*soundcloud.Link, error)
	// AddSoundCloud waits for the sign-in's approval, by the browser or a pasted address, then
	// adds the source of the account.
	AddSoundCloud(ctx context.Context, link *soundcloud.Link) (Source, error)
	// StartSoundCloudAgain starts a new sign-in for the source with key, with the app it keeps.
	StartSoundCloudAgain(ctx context.Context, key string) (*soundcloud.Link, error)
	// RelinkSoundCloud waits for the sign-in's approval, then keeps it for the source with key.
	RelinkSoundCloud(ctx context.Context, key string, link *soundcloud.Link) (Source, error)
	// RenameSoundCloud gives the source with key a new name.
	RenameSoundCloud(ctx context.Context, key, name string) (accounts.Account, error)
}

// The admin adds the SoundCloud sources the flows ask for.
var _ soundcloudAdder = (*accountAdmin)(nil)

// AddSoundCloud waits for the user to approve the SoundCloud sign-in, in the browser or by the
// address they paste, then adds the source of the account, named SoundCloud or with the first
// number from two that no source has, whose app and refresh token go to the secrets store, and
// builds and registers it. A cancel stops the wait but not the add that follows the approval.
//
// Parameters:
//   - ctx: bounds the wait.
//   - link: the sign-in.
//
// Returns:
//   - Source: the source the TUI lists.
//   - error: the wait's failure, such as a sign-in the user refused, or the secrets store or
//     database failure.
func (a *accountAdmin) AddSoundCloud(ctx context.Context, link *soundcloud.Link) (Source, error) {
	err := link.Wait(ctx)
	if err != nil {
		return Source{}, err //nolint:wrapcheck // The dialog says what failed.
	}

	ctx, cancel := finishing(ctx)
	defer cancel()

	creds, err := a.creds.get(ctx)
	if err != nil {
		return Source{}, err
	}

	name, err := a.freeName(ctx, soundcloud.Name)
	if err != nil {
		return Source{}, err
	}

	added, err := link.Add(ctx, a.db, creds, name)
	if err != nil {
		return Source{}, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	return a.enlistSoundCloud(ctx, &added, creds), nil
}

// RelinkSoundCloud waits for the user to approve the SoundCloud sign-in, then keeps the new
// sign-in for the source with key, which keeps its ID, its name and its songs in the queue, and
// builds and registers its source again in place of the old one, whose sign-in SoundCloud no
// longer takes.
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
func (a *accountAdmin) RelinkSoundCloud(ctx context.Context, key string, link *soundcloud.Link) (Source, error) {
	err := link.Wait(ctx)
	if err != nil {
		return Source{}, err //nolint:wrapcheck // The dialog says what failed.
	}

	ctx, cancel := finishing(ctx)
	defer cancel()

	creds, err := a.creds.get(ctx)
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

	return a.enlistSoundCloud(ctx, &stored, creds), nil
}

// RenameSoundCloud gives the source with key a new name, once the name is free. Its sign-in and
// its playback source stay as they are, so the session that spends its refresh tokens goes on.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the source's key.
//   - name: the new name.
//
// Returns:
//   - accounts.Account: the account as stored.
//   - error: [accounts.ErrNoAccount], a name [accounts.CheckRename] refuses, or the rename's
//     failure.
func (a *accountAdmin) RenameSoundCloud(ctx context.Context, key, name string) (accounts.Account, error) {
	return a.editAccount(ctx, key, name, nil, func(_ secrets.Store, acct *accounts.Account) (accounts.Account, error) {
		return *acct, nil
	})
}

// StartSoundCloud starts a SoundCloud sign-in with the user's app once the secrets store is open,
// so the user approves nothing gofi cannot keep. It listens for the browser on the admin's
// listen address. It sends no request.
//
// Parameters:
//   - ctx: bounds opening the store and binding the address.
//   - id: the app's client ID.
//   - secret: the app's client secret.
//
// Returns:
//   - *soundcloud.Link: the sign-in, which the caller closes.
//   - error: the secrets store failure, or as [soundcloud.StartAt] returns.
func (a *accountAdmin) StartSoundCloud(ctx context.Context, id, secret secrets.Secret) (*soundcloud.Link, error) {
	_, err := a.creds.get(ctx)
	if err != nil {
		return nil, err
	}

	return soundcloud.StartAt(ctx, a.http, id, secret, a.soundcloudListen) //nolint:wrapcheck // Named by the dialog.
}

// StartSoundCloudAgain starts a new SoundCloud sign-in for the source with key, with the app the
// secrets store keeps for it, listening on the address of the redirect address it signed in with.
//
// Parameters:
//   - ctx: bounds the reads and binding the address.
//   - key: the source's key.
//
// Returns:
//   - *soundcloud.Link: the sign-in, which the caller closes.
//   - error: the secrets store failure, [accounts.ErrNoAccount], or as [soundcloud.StartAgain]
//     returns.
func (a *accountAdmin) StartSoundCloudAgain(ctx context.Context, key string) (*soundcloud.Link, error) {
	creds, err := a.creds.get(ctx)
	if err != nil {
		return nil, err
	}

	acct, err := a.find(ctx, key)
	if err != nil {
		return nil, err
	}

	return soundcloud.StartAgain(ctx, a.http, creds, &acct) //nolint:wrapcheck // The dialog says what failed.
}

// enlistSoundCloud builds the source of a SoundCloud account as startup does, and registers it
// under the account's key when it built, in place of any source there.
//
// Parameters:
//   - ctx: bounds the credential reads.
//   - acct: the account.
//   - creds: the secrets store.
//
// Returns:
//   - Source: the source the TUI lists.
func (a *accountAdmin) enlistSoundCloud(ctx context.Context, acct *accounts.Account, creds secrets.Store) Source {
	src, sc := soundcloudSource(ctx, acct, creds, a.http)
	if sc != nil {
		a.registry.Register(src.Key, sc)
	}

	return src
}
