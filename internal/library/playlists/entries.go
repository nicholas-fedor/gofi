// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Added is what adding items to a playlist did.
type Added struct {
	// Playlist is the playlist after the add.
	Playlist Playlist
	// Added is how many items were added.
	Added int
	// Skipped is how many items were left out, as a playlist does not keep them, such as radio
	// stations.
	Skipped int
}

// Add adds items to the end of the playlist named name, in their order. Items a playlist does
// not keep, such as radio stations, are left out and counted.
//
// Parameters:
//   - ctx: bounds the write.
//   - name: the playlist's name, in any case.
//   - items: the items, as the queue holds them.
//
// Returns:
//   - Added: the playlist after the add, and how many items were added and left out.
//   - error: a refusal of no items, [ErrNotKept] when every item was left out, [ErrNoPlaylist],
//     a refusal of an add past the most entries, or the write failure.
func (l *Library) Add(ctx context.Context, name string, items []queue.Item) (Added, error) {
	if len(items) == 0 {
		return Added{}, fmt.Errorf("add to playlist: %w", errNothingToAdd)
	}

	kept := slices.DeleteFunc(slices.Clone(items), func(item queue.Item) bool { return !keeps(&item) })
	if len(kept) == 0 {
		return Added{}, fmt.Errorf("add to playlist: %w", ErrNotKept)
	}

	changed, err := l.change(ctx, "add to playlist", func(tx *sql.Tx, nowSec int64) (int64, error) {
		id, count, err := sized(ctx, tx, name)
		if err != nil {
			return 0, err
		}

		if count+len(kept) > l.most {
			return 0, errFull
		}

		for i := range kept {
			err = insertEntry(ctx, tx, id, count+i, &kept[i], nowSec)
			if err != nil {
				return 0, err
			}
		}

		return id, nil
	})
	if err != nil {
		return Added{}, err
	}

	return Added{Playlist: changed, Added: len(kept), Skipped: len(items) - len(kept)}, nil
}

// Move moves the entry at position from to position to. The entries between move by one place to
// make room, which leaves the positions dense.
//
// Parameters:
//   - ctx: bounds the write.
//   - name: the playlist's name, in any case.
//   - from: the entry's position, from 0.
//   - to: its new position, from 0.
//
// Returns:
//   - Playlist: the playlist after the change.
//   - error: [ErrNoEntry] for a position outside the playlist, [ErrNoPlaylist], or the write
//     failure.
func (l *Library) Move(ctx context.Context, name string, from, to int) (Playlist, error) {
	return l.change(ctx, "move in playlist", func(tx *sql.Tx, _ int64) (int64, error) {
		id, count, err := sized(ctx, tx, name)
		if err != nil {
			return 0, err
		}

		if min(from, to) < 0 || max(from, to) >= count {
			return 0, outside(min(from, to), max(from, to), count)
		}

		if from == to {
			return id, nil
		}

		// Each moved entry first takes its new position p as -1-p, which no entry holds. The last
		// step then turns every such position back to p.
		_, err = tx.ExecContext(ctx, `
			UPDATE playlist_entries SET position = -1 - CASE
				WHEN position = ?1 THEN ?2 WHEN ?1 < ?2 THEN position - 1 ELSE position + 1 END
			WHERE playlist_id = ?3 AND position BETWEEN ?4 AND ?5`, from, to, id, min(from, to), max(from, to))
		if err != nil {
			return 0, fmt.Errorf("move entry: %w", err)
		}

		return id, flip(ctx, tx, id)
	})
}

// Remove removes the entries at positions from the playlist named name. The entries after them move
// up, which leaves the positions dense. A position named twice removes one entry.
//
// Parameters:
//   - ctx: bounds the write.
//   - name: the playlist's name, in any case.
//   - positions: the entries' positions, from 0.
//
// Returns:
//   - Playlist: the playlist after the change.
//   - error: [ErrNoEntry] for no positions or a position outside the playlist, which removes
//     nothing. Otherwise [ErrNoPlaylist] or the write failure.
func (l *Library) Remove(ctx context.Context, name string, positions []int) (Playlist, error) {
	if len(positions) == 0 {
		return Playlist{}, fmt.Errorf("remove from playlist: %w", ErrNoEntry)
	}

	positions = slices.Compact(slices.Sorted(slices.Values(positions)))

	return l.change(ctx, "remove from playlist", func(tx *sql.Tx, _ int64) (int64, error) {
		id, count, err := sized(ctx, tx, name)
		if err != nil {
			return 0, err
		}

		if positions[0] < 0 || positions[len(positions)-1] >= count {
			return 0, outside(positions[0], positions[len(positions)-1], count)
		}

		for _, pos := range positions {
			_, err = tx.ExecContext(ctx, `DELETE FROM playlist_entries WHERE playlist_id = ? AND position = ?`,
				id, pos)
			if err != nil {
				return 0, fmt.Errorf("delete entry: %w", err)
			}
		}

		return id, renumber(ctx, tx, id)
	})
}

// keeps reports whether a playlist keeps an item. A playlist keeps what the queue plays from a
// source by an opaque ref. It leaves out radio stations, whose ref is their stream's address. It
// also leaves out any other ref that is an address, and items of no source or of the playlists
// themselves.
//
// Parameters:
//   - item: the item.
//
// Returns:
//   - bool: whether the item is kept.
func keeps(item *queue.Item) bool {
	switch item.Source {
	case "", source.RadioKey, source.PlaylistsKey:
		return false
	default:
		return item.Ref != "" && !strings.Contains(item.Ref, "://")
	}
}

// outside returns the failure of a position outside a playlist.
//
// Parameters:
//   - low: the least position asked for.
//   - high: the greatest position asked for.
//   - count: how many positions the playlist has.
//
// Returns:
//   - error: [ErrNoEntry], naming the first position outside it, from 1 as the CLI counts.
func outside(low, high, count int) error {
	pos := high
	if low < 0 {
		pos = low
	}

	return fmt.Errorf("%w: %d of %d", ErrNoEntry, pos+1, count)
}

// sized returns the ID of the playlist named name and how many entries it holds.
//
// Parameters:
//   - ctx: bounds the queries.
//   - tx: the transaction.
//   - name: the playlist's name, in any case.
//
// Returns:
//   - int64: the ID.
//   - int: the count.
//   - error: [ErrNoPlaylist], or the query failure.
func sized(ctx context.Context, tx *sql.Tx, name string) (int64, int, error) {
	id, err := idOf(ctx, tx, name)
	if err != nil {
		return 0, 0, err
	}

	var count int

	err = tx.QueryRowContext(ctx, `SELECT count(*) FROM playlist_entries WHERE playlist_id = ?`, id).Scan(&count)
	if err != nil {
		return 0, 0, fmt.Errorf("count entries: %w", err)
	}

	return id, count, nil
}

// renumber numbers a playlist's entries from 0 in their order, closing the gaps a removal left.
// SQLite checks a unique position as it updates each row, so an entry moving onto a position
// another entry still holds would fail. To avoid that, each entry first takes its new position p as
// -1-p, which no entry has. Then a second update turns every such position back into p.
//
// Parameters:
//   - ctx: bounds the writes.
//   - tx: the transaction.
//   - id: the playlist's ID.
//
// Returns:
//   - error: the write failure.
func renumber(ctx context.Context, tx *sql.Tx, id int64) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE playlist_entries SET position = -1 - ranked.place
		FROM (SELECT id, row_number() OVER (ORDER BY position) - 1 AS place
			FROM playlist_entries WHERE playlist_id = ?1) AS ranked
		WHERE playlist_entries.id = ranked.id`, id)
	if err != nil {
		return fmt.Errorf("renumber entries: %w", err)
	}

	return flip(ctx, tx, id)
}

// flip turns each position stored as -1-p into p, ending a renumbering.
//
// Parameters:
//   - ctx: bounds the write.
//   - tx: the transaction.
//   - id: the playlist's ID.
//
// Returns:
//   - error: the write failure.
func flip(ctx context.Context, tx *sql.Tx, id int64) error {
	_, err := tx.ExecContext(ctx, `UPDATE playlist_entries SET position = -1 - position
		WHERE playlist_id = ? AND position < 0`, id)
	if err != nil {
		return fmt.Errorf("renumber entries: %w", err)
	}

	return nil
}
