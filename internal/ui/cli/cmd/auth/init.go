// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"context"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
)

// stores holds what auth init reaches the credential stores through.
type stores struct {
	// keyring is the OS keyring store.
	keyring secrets.Store
	// ask asks for the passphrase of a new file.
	ask secrets.Asker
	// file sets the scrypt work factor of a new file.
	file secrets.FileOptions
}

// chooseBackend chooses where credentials are stored. The keyring must answer before it is
// chosen. The file is created with a passphrase asked for twice.
//
// Parameters:
//   - ctx: bounds the keyring check and the settings write.
//   - out: where the result is reported.
//   - sess: the session whose settings record the choice.
//   - backend: [secrets.BackendKeyring] or [secrets.BackendFile].
//   - reach: the keyring, the passphrase prompt and the file's work factor.
//
// Returns:
//   - error: [secrets.ErrUnavailable], [session.ErrPassphraseMismatch], [secrets.ErrFileExists], or
//     the failure.
func chooseBackend(ctx context.Context, out io.Writer, sess *session.Session, backend string, reach *stores) error {
	var where string

	switch backend {
	case secrets.BackendKeyring:
		err := reach.keyring.Check(ctx)
		if err != nil {
			return fmt.Errorf("%w (run gofi auth init --backend file to use an encrypted file instead)", err)
		}

		where = "the OS keyring"
	case secrets.BackendFile:
		_, err := sess.CreateSecretsFile(ctx, reach.ask, reach.file)
		if err != nil {
			return err //nolint:wrapcheck // session errors already say what failed.
		}

		where = sess.Dirs.SecretsFile()
	default:
		return fmt.Errorf("%w: %q", secrets.ErrUnknownBackend, backend)
	}

	_, err := sess.Settings.Set(ctx, settings.SecretsBackendKey, []string{backend})
	if err != nil {
		return fmt.Errorf("save backend: %w", err)
	}

	return output.Line(out, "Credentials are stored in %s.\n", where)
}
