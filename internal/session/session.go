// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package session

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/instance"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Session owns a data directory until it is closed.
type Session struct {
	// Store is the open database.
	Store *store.Store
	// Settings reads and writes settings.
	Settings *settings.Settings
	// lock is the instance lock, or nil for a session from [OpenReadOnly].
	lock *instance.Lock
	// Dirs are the resolved directories.
	Dirs dirs.Dirs
}

// Open resolves gofi's directories, takes the instance lock and opens the database.
//
// Params:
//   - ctx: bounds opening and migrating the database.
//   - dataOverride: replaces the data directory when not empty.
//
// Returns:
//   - The session, or an error. [instance.ErrAlreadyRunning] means another gofi owns the data.
func Open(ctx context.Context, dataOverride string) (*Session, error) {
	resolved, err := dirs.Resolve(dataOverride)
	if err != nil {
		return nil, fmt.Errorf("open session: %w", err)
	}

	err = resolved.Ensure()
	if err != nil {
		return nil, fmt.Errorf("open session: %w", err)
	}

	lock, err := instance.Acquire(ctx, resolved.Lock())
	if err != nil {
		return nil, fmt.Errorf("%w (data directory %s)", err, resolved.Data)
	}

	db, err := store.Open(ctx, resolved.Database(), store.Options{})
	if err != nil {
		return nil, errors.Join(err, lock.Release())
	}

	return &Session{
		Dirs:     resolved,
		Store:    db,
		Settings: settings.New(db, settings.Builtin()),
		lock:     lock,
	}, nil
}

// Backend reads where credentials are kept: the secrets.backend setting, [secrets.BackendKeyring]
// or [secrets.BackendFile].
//
// Parameters:
//   - ctx: bounds the settings read.
//
// Returns:
//   - string: the backend.
//   - error: the settings failure.
func (s *Session) Backend(ctx context.Context) (string, error) {
	backend, err := s.Settings.Get(ctx, settings.SecretsBackendKey)
	if err != nil {
		return "", fmt.Errorf("read secrets backend: %w", err)
	}

	return backend.Text, nil
}

// Close closes the database and releases the lock, which a read-only session does not hold.
//
// Returns:
//   - error: the failures to close the database and to release the lock, joined.
func (s *Session) Close() error {
	err := s.Store.Close()
	if s.lock != nil {
		err = errors.Join(err, s.lock.Release())
	}

	return err
}

// Secrets opens the credential store the settings name and checks that it can be used. The
// file store asks for its passphrase through ask.
//
// Parameters:
//   - ctx: bounds the settings read and the check.
//   - ask: asks for the secrets file's passphrase.
//
// Returns:
//   - secrets.Store: the store.
//   - error: [secrets.ErrUnavailable], [secrets.ErrNoFile], [secrets.ErrWrongPassphrase], or the
//     settings failure.
//
//nolint:ireturn // The backend is chosen at run time.
func (s *Session) Secrets(ctx context.Context, ask secrets.Asker) (secrets.Store, error) {
	backend, err := s.Backend(ctx)
	if err != nil {
		return nil, err
	}

	creds, err := secrets.Open(backend, s.Dirs.SecretsFile(), ask(passphraseLabel))
	if err != nil {
		return nil, fmt.Errorf("open secrets: %w", err)
	}

	err = creds.Check(ctx)
	if err != nil {
		return nil, fmt.Errorf("open secrets: %w", err)
	}

	return creds, nil
}
