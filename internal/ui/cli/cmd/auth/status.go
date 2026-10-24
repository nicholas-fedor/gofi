// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// showStatus reports where credentials are stored and whether that store can be used. It does
// not unlock the file, so it never asks for the passphrase.
//
// Parameters:
//   - ctx: bounds the keyring check and the settings read.
//   - out: where the report goes.
//   - sess: the session whose settings name the store.
//   - keyring: the OS keyring store.
//
// Returns:
//   - error: [secrets.ErrUnavailable] or [secrets.ErrNoFile] when the store cannot be used, or
//     the read or write failure.
func showStatus(ctx context.Context, out io.Writer, sess *session.Session, keyring secrets.Store) error {
	value, err := sess.Settings.Get(ctx, settings.SecretsBackendKey)
	if err != nil {
		return fmt.Errorf("read backend: %w", err)
	}

	var report string

	switch value.Text {
	case secrets.BackendKeyring:
		report, err = "OS keyring", keyring.Check(ctx)
	case secrets.BackendFile:
		report, err = fileStatus(sess.Dirs.SecretsFile())
	default:
		return fmt.Errorf("%w: %q", secrets.ErrUnknownBackend, value.Text)
	}

	_, writeErr := fmt.Fprintf(out, "backend  %s\nstore    %s\n", value.Text, report)
	if writeErr != nil {
		return fmt.Errorf("write status: %w", writeErr)
	}

	return err
}

// fileStatus describes the secrets file without unlocking it.
//
// Parameters:
//   - path: the secrets file.
//
// Returns:
//   - string: the path and its permissions.
//   - error: [secrets.ErrNoFile] when it is missing, or the stat failure.
func fileStatus(path string) (string, error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return path + " (missing)", secrets.ErrNoFile
	}

	if err != nil {
		return path, fmt.Errorf("check secrets file: %w", err)
	}

	return fmt.Sprintf("%s (mode %04o)", path, info.Mode().Perm()), nil
}
