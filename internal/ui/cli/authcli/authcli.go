// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package authcli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// Options holds what Init and Status reach the stores through.
type Options struct {
	// Keyring is the OS keyring store.
	Keyring secrets.Store
	// Ask asks for the passphrase of a new file.
	Ask secrets.Asker
	// File sets the scrypt work factor of a new file.
	File secrets.FileOptions
}

// backendKey is the setting that names the credential store.
const backendKey = "secrets.backend"

// Init chooses where credentials are stored. The keyring must answer before it is chosen. The
// file is created with a passphrase asked for twice.
//
// Parameters:
//   - ctx: bounds the keyring check and the settings write.
//   - out: where the result is reported.
//   - sess: the session whose settings record the choice.
//   - backend: [secrets.BackendKeyring] or [secrets.BackendFile].
//   - opts: the keyring, the passphrase prompt and the file's work factor.
//
// Returns:
//   - error: [secrets.ErrUnavailable], [session.ErrPassphraseMismatch], [secrets.ErrFileExists], or
//     the failure.
func Init(ctx context.Context, out io.Writer, sess *session.Session, backend string, opts *Options) error {
	var where string

	switch backend {
	case secrets.BackendKeyring:
		err := opts.Keyring.Check(ctx)
		if err != nil {
			return fmt.Errorf("%w (run gofi auth init --backend file to use an encrypted file instead)", err)
		}

		where = "the OS keyring"
	case secrets.BackendFile:
		_, err := sess.CreateSecretsFile(ctx, opts.Ask, opts.File)
		if err != nil {
			return err //nolint:wrapcheck // session errors already say what failed.
		}

		where = sess.Dirs.SecretsFile()
	default:
		return fmt.Errorf("%w: %q", secrets.ErrUnknownBackend, backend)
	}

	_, err := sess.Settings.Set(ctx, backendKey, []string{backend})
	if err != nil {
		return fmt.Errorf("save backend: %w", err)
	}

	_, err = fmt.Fprintf(out, "Credentials are stored in %s.\n", where)
	if err != nil {
		return fmt.Errorf("write result: %w", err)
	}

	return nil
}

// Status reports where credentials are stored and whether that store can be used. It does not
// unlock the file, so it never asks for the passphrase.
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
func Status(ctx context.Context, out io.Writer, sess *session.Session, keyring secrets.Store) error {
	value, err := sess.Settings.Get(ctx, backendKey)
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
