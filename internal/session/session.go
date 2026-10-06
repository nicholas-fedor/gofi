// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package session opens what a gofi process needs to own its data directory: the instance lock,
// the database and the settings.
package session

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/instance"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Session owns a data directory until it is closed.
type Session struct {
	// Store is the open database.
	Store *store.Store
	// Settings reads and writes settings.
	Settings *settings.Settings
	lock     *instance.Lock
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

// Close closes the database and releases the lock.
func (s *Session) Close() error {
	return errors.Join(s.Store.Close(), s.lock.Release())
}
