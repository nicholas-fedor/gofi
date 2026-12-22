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
	"runtime"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// showStatus reports where credentials are stored and whether that store can be used. It does not
// unlock the file, so it never asks for the passphrase.
//
// Parameters:
//   - ctx: bounds the keyring check and the settings read.
//   - out: where the report goes.
//   - sess: the session whose settings select the store.
//   - keyring: the OS keyring store.
//
// Returns:
//   - error: [secrets.ErrUnavailable] or [secrets.ErrNoFile] when the store cannot be used, or the
//     read or write failure.
func showStatus(ctx context.Context, out io.Writer, sess *session.Session, keyring secrets.Store) error {
	backend, err := sess.Backend(ctx)
	if err != nil {
		return err //nolint:wrapcheck // The session says what failed.
	}

	var report string

	switch backend {
	case secrets.BackendKeyring:
		report, err = "OS keyring", keyring.Check(ctx)
	case secrets.BackendFile:
		report, err = fileStatus(sess.Dirs.SecretsFile())
	default:
		return fmt.Errorf("%w: %q", secrets.ErrUnknownBackend, backend)
	}

	_, writeErr := fmt.Fprintf(out, "backend  %s\nstore    %s\n", backend, report)
	if writeErr != nil {
		return fmt.Errorf("write status: %w", writeErr)
	}

	return err
}

// fileStatus returns the path of the secrets file with its permissions, without unlocking it. On
// Windows it returns the path alone, because a file there takes the access list of its folder.
//
// Parameters:
//   - path: the secrets file.
//
// Returns:
//   - string: the path and any permissions.
//   - error: [secrets.ErrNoFile] when it is missing, or the stat failure.
func fileStatus(path string) (string, error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return path + " (missing)", secrets.ErrNoFile
	}

	if err != nil {
		return path, fmt.Errorf("check secrets file: %w", err)
	}

	if runtime.GOOS == "windows" {
		return path, nil
	}

	return fmt.Sprintf("%s (mode %04o)", path, info.Mode().Perm()), nil
}
