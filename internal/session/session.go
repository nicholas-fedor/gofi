// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package session

import (
	"context"
	"errors"
	"fmt"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session/instance"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Session is the open database and settings of a data directory, with the instance lock unless the
// session is read-only, until it is closed.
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

// A session records where credentials are kept.
var _ secrets.Choice = (*Session)(nil)

// Open resolves gofi's directories, takes the instance lock, and opens the database.
//
// Parameters:
//   - ctx: bounds opening and migrating the database.
//   - dataOverride: replaces the data directory when not empty.
//
// Returns:
//   - *Session: the session.
//   - error: [instance.ErrAlreadyRunning] when another gofi runs on the data directory, or the
//     failure to resolve the directories or open the database.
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

// Backend reads where credentials are kept from the secrets.backend setting, which is
// [secrets.BackendKeyring] or [secrets.BackendFile].
//
// Parameters:
//   - ctx: bounds the settings read.
//
// Returns:
//   - string: the backend.
//   - error: the settings failure.
func (s *Session) Backend(ctx context.Context) (string, error) {
	backend, err := settings.Get(ctx, s.Settings, settings.SecretsBackend)
	if err != nil {
		return "", fmt.Errorf("read secrets backend: %w", err)
	}

	return backend, nil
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

// LogStart logs where the session keeps gofi's data, and the database files whose group or other
// permissions opening it took away.
//
// Parameters:
//   - log: the logger.
func (s *Session) LogStart(log *zerolog.Logger) {
	log.Info().Str("data", s.Dirs.Data).Msg("starting")

	if tightened := s.Store.Tightened(); len(tightened) > 0 {
		log.Info().Strs("files", tightened).Msg("made the database files readable by the owner only")
	}
}

// SetBackend records where credentials are kept in the secrets.backend setting.
//
// Parameters:
//   - ctx: bounds the write.
//   - backend: [secrets.BackendKeyring] or [secrets.BackendFile].
//
// Returns:
//   - error: the settings failure, naming the setting.
func (s *Session) SetBackend(ctx context.Context, backend string) error {
	err := settings.Put(ctx, s.Settings, settings.SecretsBackend, backend)

	return err //nolint:wrapcheck // Settings errors name the setting, and callers say what they saved.
}
