// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
)

// Manager starts the SoundCloud sign-ins of the running gofi, adds the SoundCloud sources they
// approve, signs in to a source again, and renames one, through the manager of its sources.
type Manager struct {
	// accounts finds, names, stores and registers the sources.
	accounts *accounts.Manager
	// listen is the loopback address a new sign-in listens on for the browser, such as
	// [ListenAddress].
	listen string
	// base is the base URL of a server with SoundCloud's paths, or "" for SoundCloud.
	base string
}

// NewManager returns the manager of the SoundCloud sources.
//
// Parameters:
//   - accts: the manager of the running gofi's sources.
//   - listen: the loopback address a new sign-in listens on for the browser.
//   - base: the base URL of a server with SoundCloud's paths, such as the end-to-end tests'
//     fake, or "" for SoundCloud.
//
// Returns:
//   - *Manager: the manager.
func NewManager(accts *accounts.Manager, listen, base string) *Manager {
	return &Manager{accounts: accts, listen: listen, base: base}
}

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
//   - Connection: the new source's connection.
//   - error: the wait's failure, such as a sign-in the user refused, or the secrets store or
//     database failure.
func (m *Manager) AddSoundCloud(ctx context.Context, link *Link) (Connection, error) {
	err := link.Wait(ctx)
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

	added, err := link.Add(ctx, m.accounts.DB(), creds, name)
	if err != nil {
		return Connection{}, err
	}

	return Enlist(ctx, &added, creds, m.accounts.Client(), m.base, m.accounts), nil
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
//   - Connection: the source's new connection.
//   - error: the wait's failure, the secrets store failure, [accounts.ErrNoAccount], or the
//     relink's failure.
func (m *Manager) RelinkSoundCloud(ctx context.Context, key string, link *Link) (Connection, error) {
	err := link.Wait(ctx)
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

	return Enlist(ctx, &stored, creds, m.accounts.Client(), m.base, m.accounts), nil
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
func (m *Manager) RenameSoundCloud(ctx context.Context, key, name string) (accounts.Account, error) {
	return m.accounts.Rename(ctx, key, name)
}

// StartSoundCloud starts a SoundCloud sign-in with the user's app once the secrets store is open,
// so the user approves nothing gofi cannot keep. It listens for the browser on the manager's
// listen address. It sends no request.
//
// Parameters:
//   - ctx: bounds opening the store and binding the address.
//   - id: the app's client ID.
//   - secret: the app's client secret.
//
// Returns:
//   - *Link: the sign-in, which the caller closes.
//   - error: the secrets store failure, or as [StartAt] returns.
func (m *Manager) StartSoundCloud(ctx context.Context, id, secret secrets.Secret) (*Link, error) {
	_, err := m.accounts.OpenSecrets(ctx)
	if err != nil {
		return nil, err
	}

	return StartAt(ctx, m.accounts.Client(), m.base, id, secret, m.listen)
}

// StartSoundCloudAgain starts a new SoundCloud sign-in for the source with key, with the app the
// secrets store keeps for it, listening on the address of the redirect address it signed in with.
//
// Parameters:
//   - ctx: bounds the reads and binding the address.
//   - key: the source's key.
//
// Returns:
//   - *Link: the sign-in, which the caller closes.
//   - error: the secrets store failure, [accounts.ErrNoAccount], or as [StartAgain] returns.
func (m *Manager) StartSoundCloudAgain(ctx context.Context, key string) (*Link, error) {
	creds, err := m.accounts.OpenSecrets(ctx)
	if err != nil {
		return nil, err
	}

	acct, err := m.accounts.ByKey(ctx, key)
	if err != nil {
		return nil, err
	}

	return StartAgain(ctx, m.accounts.Client(), m.base, creds, &acct)
}
