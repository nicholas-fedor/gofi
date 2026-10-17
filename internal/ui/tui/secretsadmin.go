// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// keepFileFunc creates or unlocks the encrypted secrets file, asking for its passphrase through
// ask, keeps credentials in it from now on, and returns its store.
type keepFileFunc func(ctx context.Context, ask secrets.Asker) (secrets.Store, error)

// The admin opens the secrets store the flows keep credentials in.
var _ SecretsKeeper = (*accountAdmin)(nil)

// CheckSecrets opens the secrets store the flows keep credentials in, when startup did not.
//
// Parameters:
//   - ctx: bounds opening the store.
//
// Returns:
//   - error: a failure wrapping [secrets.ErrUnavailable] when the keyring cannot be reached,
//     [secrets.ErrLocked] or [secrets.ErrNoFile] for the secrets file, [secrets.ErrNotOpen], or the
//     failure to open the store.
func (a *accountAdmin) CheckSecrets(ctx context.Context) error {
	_, err := a.creds.get(ctx)

	return err
}

// KeepSecretsFile creates or unlocks the encrypted secrets file, asking for its passphrase
// through ask, and keeps credentials in it from now on, in place of the store the settings
// named. Servers whose credentials are in that store keep them there, so they need signing in
// to again.
//
// Parameters:
//   - ctx: bounds the prompts and the settings write.
//   - ask: asks for the passphrase.
//
// Returns:
//   - error: [secrets.ErrNotOpen] when the admin cannot open the file, or the failure to create or
//     unlock it.
func (a *accountAdmin) KeepSecretsFile(ctx context.Context, ask secrets.Asker) error {
	if a.keepFile == nil {
		return secrets.ErrNotOpen
	}

	store, err := a.keepFile(ctx, ask)
	if err != nil {
		return err
	}

	a.creds.keep(store)

	return nil
}

// useSecretsFileLater returns how the No keyring available dialog keeps credentials in the
// encrypted secrets file while the TUI runs: through the session, which creates the file or
// unlocks it and saves the choice.
//
// Parameters:
//   - sess: the session with the secrets settings and the file's path.
//
// Returns:
//   - keepFileFunc: creates or unlocks the file.
func useSecretsFileLater(sess *session.Session) keepFileFunc {
	opts := secrets.FileOptions{WorkFactor: 0}

	return func(ctx context.Context, ask secrets.Asker) (secrets.Store, error) {
		return sess.UseSecretsFile(ctx, ask, opts)
	}
}
