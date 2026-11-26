// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// Create creates an empty playlist named name, with its words joined by single spaces.
//
// Parameters:
//   - ctx: bounds the write.
//   - name: the name, unique without case.
//
// Returns:
//   - Playlist: the playlist created.
//   - error: [ErrBadName], [ErrExists], or the write failure.
func (l *Library) Create(ctx context.Context, name string) (Playlist, error) {
	name = cleanName(name)

	err := checkName(name)
	if err != nil {
		return Playlist{}, err
	}

	return l.change(ctx, "create playlist", func(tx *sql.Tx, nowSec int64) (int64, error) {
		err := taken(ctx, tx, name, 0)
		if err != nil {
			return 0, err
		}

		var id int64

		err = tx.QueryRowContext(ctx, `
			INSERT INTO playlists (name, name_key, created, updated) VALUES (?, ?, ?, ?) RETURNING id`,
			name, foldKey(name), nowSec, nowSec).Scan(&id)
		if err != nil {
			return 0, fmt.Errorf("insert playlist: %w", err)
		}

		return id, nil
	})
}

// Delete deletes a playlist with its entries, as the user confirmed it: the playlist with the ID
// and the count of entries the question showed. A playlist renamed since keeps its ID, and is
// deleted under its new name.
//
// Parameters:
//   - ctx: bounds the write.
//   - id: the playlist's ID.
//   - count: how many entries the question showed it holding.
//
// Returns:
//   - Playlist: the playlist as it was before it was deleted.
//   - error: [ErrNoPlaylist] for a playlist gone since, [ErrChanged] for one whose count
//     changed, or the write failure.
func (l *Library) Delete(ctx context.Context, id int64, count int) (Playlist, error) {
	var deleted Playlist

	err := l.db.Write(ctx, func(tx *sql.Tx) error {
		var err error

		deleted, err = summary(ctx, tx, id)
		if err != nil {
			return err
		}

		if deleted.Count != count {
			return fmt.Errorf("%w: %d entries, not %d", ErrChanged, deleted.Count, count)
		}

		_, err = tx.ExecContext(ctx, `DELETE FROM playlists WHERE id = ?`, id)
		if err != nil {
			return fmt.Errorf("delete playlist: %w", err)
		}

		return nil
	})
	if err != nil {
		return Playlist{}, fmt.Errorf("delete playlist: %w", err)
	}

	l.changed()

	return deleted, nil
}

// Rename renames the playlist named name to newName, which may differ from it only in case.
//
// Parameters:
//   - ctx: bounds the write.
//   - name: the playlist's name, in any case.
//   - newName: the new name.
//
// Returns:
//   - Playlist: the playlist renamed.
//   - error: [ErrBadName] for the new name, [ErrNoPlaylist], [ErrExists], or the write failure.
func (l *Library) Rename(ctx context.Context, name, newName string) (Playlist, error) {
	newName = cleanName(newName)

	err := checkName(newName)
	if err != nil {
		return Playlist{}, err
	}

	return l.change(ctx, "rename playlist", func(tx *sql.Tx, nowSec int64) (int64, error) {
		id, err := idOf(ctx, tx, name)
		if err != nil {
			return 0, err
		}

		err = taken(ctx, tx, newName, id)
		if err != nil {
			return 0, err
		}

		_, err = tx.ExecContext(ctx, `UPDATE playlists SET name = ?, name_key = ?, updated = ? WHERE id = ?`,
			newName, foldKey(newName), nowSec, id)
		if err != nil {
			return 0, fmt.Errorf("update playlist: %w", err)
		}

		return id, nil
	})
}

// change runs one change to a playlist in a write transaction and marks the playlist updated. It
// returns the playlist as the change left it, read in the same transaction.
//
// Parameters:
//   - ctx: bounds the write.
//   - action: what the change does, for its failure.
//   - apply: the change, given the transaction and the time in Unix seconds. It returns the ID of
//     the playlist it changed.
//
// Returns:
//   - Playlist: the playlist after the change.
//   - error: the failure of apply, or of the write.
func (l *Library) change(
	ctx context.Context, action string, apply func(tx *sql.Tx, nowSec int64) (int64, error),
) (Playlist, error) {
	var changed Playlist

	nowSec := l.now().Unix()

	err := l.db.Write(ctx, func(tx *sql.Tx) error {
		id, err := apply(tx, nowSec)
		if err != nil {
			return err
		}

		_, err = tx.ExecContext(ctx, `UPDATE playlists SET updated = ? WHERE id = ?`, nowSec, id)
		if err != nil {
			return fmt.Errorf("mark playlist updated: %w", err)
		}

		changed, err = summary(ctx, tx, id)

		return err
	})
	if err != nil {
		return Playlist{}, fmt.Errorf("%s: %w", action, err)
	}

	l.changed()

	return changed, nil
}

// idOf returns the ID of the playlist named name, in a transaction.
//
// Parameters:
//   - ctx: bounds the query.
//   - tx: the transaction.
//   - name: the playlist's name, in any case.
//
// Returns:
//   - int64: the ID.
//   - error: [ErrNoPlaylist], or the query failure.
func idOf(ctx context.Context, tx *sql.Tx, name string) (int64, error) {
	name = cleanName(name)

	var id int64

	err := tx.QueryRowContext(ctx, `SELECT id FROM playlists WHERE name_key = ?`, foldKey(name)).Scan(&id)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return 0, fmt.Errorf("%w: %s", ErrNoPlaylist, name)
	case err != nil:
		return 0, fmt.Errorf("find playlist: %w", err)
	default:
		return id, nil
	}
}

// summary returns the playlist whose ID is id, in a transaction.
//
// Parameters:
//   - ctx: bounds the query.
//   - tx: the transaction.
//   - id: the playlist's ID.
//
// Returns:
//   - Playlist: the playlist, with its count and duration.
//   - error: [ErrNoPlaylist], or the query failure.
func summary(ctx context.Context, tx *sql.Tx, id int64) (Playlist, error) {
	found, err := summaries(ctx, tx, `WHERE p.id = ?`, ``, id)
	if err != nil {
		return Playlist{}, err
	}

	if len(found) == 0 {
		return Playlist{}, fmt.Errorf("%w: ID %d", ErrNoPlaylist, id)
	}

	return found[0], nil
}

// taken refuses a name another playlist has, in any case.
//
// Parameters:
//   - ctx: bounds the query.
//   - tx: the transaction.
//   - name: the cleaned name.
//   - self: the ID of the playlist taking the name, which may keep it, or 0.
//
// Returns:
//   - error: [ErrExists], or the query failure.
func taken(ctx context.Context, tx *sql.Tx, name string, self int64) error {
	var others int

	err := tx.QueryRowContext(ctx, `SELECT count(*) FROM playlists WHERE name_key = ? AND id != ?`,
		foldKey(name), self).Scan(&others)
	if err != nil {
		return fmt.Errorf("check name: %w", err)
	}

	if others > 0 {
		return fmt.Errorf("%w: %s", ErrExists, name)
	}

	return nil
}
