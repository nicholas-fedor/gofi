// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/playback"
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

// atEnd stands for the position after a playlist's last entry.
const atEnd = -1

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
//   - error: [ErrNothingToAdd], [ErrNotKept] when every item was left out, [ErrNoPlaylist],
//     [ErrFull], or the write failure.
func (l *Library) Add(ctx context.Context, name string, items []playback.Item) (Added, error) {
	return l.insertAt(ctx, name, atEnd, items)
}

// Insert adds items to the playlist named name at position at, in their order. The entries from
// there on move down. Items a playlist does not keep are left out and counted, as [Library.Add]
// does.
//
// Parameters:
//   - ctx: bounds the write.
//   - name: the playlist's name, in any case.
//   - at: where the first item goes, from 0 to the playlist's count.
//   - items: the items, as the queue holds them.
//
// Returns:
//   - Added: the playlist after the add, and how many items were added and left out.
//   - error: [ErrNoEntry] for a position outside the playlist, the errors [Library.Add]
//     returns, or the write failure.
func (l *Library) Insert(ctx context.Context, name string, at int, items []playback.Item) (Added, error) {
	if at < 0 {
		return Added{}, fmt.Errorf("add to playlist: %w: %d", ErrNoEntry, at)
	}

	return l.insertAt(ctx, name, at, items)
}

// Move moves the entry at position from to position to. The entries between move by one place to
// make room, so the positions stay dense.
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
// up, so the positions stay dense. A position named twice removes one entry.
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

// insertAt adds the items a playlist keeps at position at, or at the end when at is -1.
//
// Parameters:
//   - ctx: bounds the write.
//   - name: the playlist's name, in any case.
//   - at: where the first item goes, or -1 for the end.
//   - items: the items.
//
// Returns:
//   - Added: the playlist after the add, and how many items were added and left out.
//   - error: as [Library.Insert] returns.
func (l *Library) insertAt(ctx context.Context, name string, at int, items []playback.Item) (Added, error) {
	if len(items) == 0 {
		return Added{}, fmt.Errorf("add to playlist: %w", ErrNothingToAdd)
	}

	kept := slices.DeleteFunc(slices.Clone(items), func(item playback.Item) bool { return !keeps(&item) })
	if len(kept) == 0 {
		return Added{}, fmt.Errorf("add to playlist: %w", ErrNotKept)
	}

	changed, err := l.change(ctx, "add to playlist", func(tx *sql.Tx, nowSec int64) (int64, error) {
		id, count, err := sized(ctx, tx, name)
		if err != nil {
			return 0, err
		}

		first, err := l.room(at, count, len(kept))
		if err != nil {
			return 0, err
		}

		err = shift(ctx, tx, id, first, len(kept))
		if err != nil {
			return 0, err
		}

		for i := range kept {
			err = insertEntry(ctx, tx, id, first+i, &kept[i], nowSec)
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

// room returns where an add of adding entries starts in a playlist of count entries.
//
// Parameters:
//   - at: where the add asks to start, or -1 for the end.
//   - count: how many entries the playlist holds.
//   - adding: how many entries the add adds.
//
// Returns:
//   - int: the position of the first entry added.
//   - error: [ErrNoEntry] for a position past the end, or [ErrFull].
func (l *Library) room(at, count, adding int) (int, error) {
	if at == atEnd {
		at = count
	}

	if at > count {
		return 0, outside(at, at, count+1)
	}

	if count+adding > l.most {
		return 0, ErrFull
	}

	return at, nil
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
func keeps(item *playback.Item) bool {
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

// shift moves the entries from position at on down by n places, to make room for n entries.
//
// Parameters:
//   - ctx: bounds the writes.
//   - tx: the transaction.
//   - id: the playlist's ID.
//   - at: the first position to move.
//   - n: how many places.
//
// Returns:
//   - error: the write failure.
func shift(ctx context.Context, tx *sql.Tx, id int64, at, n int) error {
	_, err := tx.ExecContext(ctx, `UPDATE playlist_entries SET position = -1 - (position + ?)
		WHERE playlist_id = ? AND position >= ?`, n, id, at)
	if err != nil {
		return fmt.Errorf("make room: %w", err)
	}

	return flip(ctx, tx, id)
}

// renumber numbers a playlist's entries from 0 in their order, closing the gaps a removal left.
// SQLite checks a unique position as it updates each row, so an entry moving onto a position
// another entry still holds would fail. So each entry first takes its new position p as -1-p, which
// no entry holds. Then a second update turns every such position back into p.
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
