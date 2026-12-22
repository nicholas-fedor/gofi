// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package resume

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// queueInsert writes one queue row.
const queueInsert = `
	INSERT INTO queue (seq, play_pos, ` + store.TrackColumns + `, track_count, from_source, from_ref)
	VALUES (?, ?, ` + store.TrackValues + `, ?, ?, ?)`

// saveQueue writes saved to the store, replacing what was there.
//
// Parameters:
//   - ctx: bounds the write.
//   - db: the database.
//   - saved: the state to write.
//
// Returns:
//   - error: the write failure.
func saveQueue(ctx context.Context, db *store.Store, saved *queue.Saved) error {
	err := db.Write(ctx, func(tx *sql.Tx) error {
		err := writeQueue(ctx, tx, saved)
		if err != nil {
			return err
		}

		return writePlayer(ctx, tx, saved)
	})
	if err != nil {
		return fmt.Errorf("save resume state: %w", err)
	}

	return nil
}

// savePlayer writes the player state of saved alone, which is the current entry, the position, the
// volume, and the modes. The queue must be the one saved last.
//
// Parameters:
//   - ctx: cancellation for the write.
//   - db: the store to write.
//   - saved: the state to save.
//
// Returns:
//   - error: the write failure.
func savePlayer(ctx context.Context, db *store.Store, saved *queue.Saved) error {
	err := db.Write(ctx, func(tx *sql.Tx) error { return writePlayer(ctx, tx, saved) })
	if err != nil {
		return fmt.Errorf("save resume state: %w", err)
	}

	return nil
}

// writeQueue replaces the saved queue with the items of saved, by added order, each with the place
// it plays at.
//
// Parameters:
//   - ctx: cancellation for the writes.
//   - tx: the transaction to write in.
//   - saved: the state to save.
//
// Returns:
//   - error: the write failure.
func writeQueue(ctx context.Context, tx *sql.Tx, saved *queue.Saved) error {
	_, err := tx.ExecContext(ctx, "DELETE FROM queue")
	if err != nil {
		return fmt.Errorf("save queue: %w", err)
	}

	insert, err := tx.PrepareContext(ctx, queueInsert)
	if err != nil {
		return fmt.Errorf("save queue: %w", err)
	}

	defer insert.Close()

	// Rows are written by added order, and play_pos records where each plays.
	playPos := make([]int, len(saved.Items)) //nolint:makezero // Filled by index, not append.
	for pos, i := range saved.Order {
		playPos[i] = pos
	}

	for i := range saved.Items {
		item := &saved.Items[i]

		args := append(append([]any{i + 1, playPos[i]}, store.TrackArgs(&item.Track)...),
			item.TrackCount, item.From.Source, item.From.Ref)

		_, err = insert.ExecContext(ctx, args...)
		if err != nil {
			return fmt.Errorf("save queue: %w", err)
		}
	}

	return nil
}

// writePlayer writes the current entry, the position, the volume, and the modes of saved.
//
// Parameters:
//   - ctx: cancellation for the write.
//   - tx: the transaction to write in.
//   - saved: the state to save.
//
// Returns:
//   - error: the write failure.
func writePlayer(ctx context.Context, tx *sql.Tx, saved *queue.Saved) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO player_state (id, current_seq, position_ms, volume, repeat_mode, shuffle)
		VALUES (1, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET current_seq = excluded.current_seq,
			position_ms = excluded.position_ms, volume = excluded.volume,
			repeat_mode = excluded.repeat_mode, shuffle = excluded.shuffle`,
		saved.Current+1, saved.Position.Milliseconds(), saved.Volume, int(saved.Repeat),
		saved.Shuffle)
	if err != nil {
		return fmt.Errorf("save player state: %w", err)
	}

	return nil
}

// LoadFrom returns what reads the state db saved, for what takes the saved queue as a function,
// such as a library a command adds to from it without a running gofi.
//
// Parameters:
//   - db: the database.
//
// Returns:
//   - func(context.Context) (queue.Saved, error): reads the saved state.
func LoadFrom(db *store.Store) func(ctx context.Context) (queue.Saved, error) {
	return func(ctx context.Context) (queue.Saved, error) {
		return load(ctx, db)
	}
}

// load reads the saved state. With nothing saved it returns an empty queue at full volume.
//
// Parameters:
//   - ctx: bounds the reads.
//   - db: the database.
//
// Returns:
//   - queue.Saved: the saved state.
//   - error: the read failure.
func load(ctx context.Context, db *store.Store) (queue.Saved, error) {
	saved := queue.Saved{
		Items:    nil,
		Order:    nil,
		Current:  -1,
		Position: 0,
		Volume:   1,
		Repeat:   queue.RepeatOff,
		Shuffle:  false,
	}

	rows, err := db.Read().QueryContext(ctx,
		`SELECT play_pos, `+store.TrackColumns+`, track_count, from_source, from_ref
		 FROM queue ORDER BY seq`)
	if err != nil {
		return queue.Saved{}, fmt.Errorf("load queue: %w", err)
	}

	defer rows.Close()

	var playPos []int

	for rows.Next() {
		var (
			item queue.Item
			pos  int
		)

		track := store.ScanTrack(&item.Track)

		err = rows.Scan(append(append([]any{&pos}, track.Dest()...),
			&item.TrackCount, &item.From.Source, &item.From.Ref)...)
		if err != nil {
			return queue.Saved{}, fmt.Errorf("load queue: %w", err)
		}

		track.Finish()

		saved.Items = append(saved.Items, item)
		playPos = append(playPos, pos)
	}

	err = rows.Err()
	if err != nil {
		return queue.Saved{}, fmt.Errorf("load queue: %w", err)
	}

	saved.Order = playOrder(playPos)

	err = loadPlayerState(ctx, db, &saved)
	if err != nil {
		return queue.Saved{}, err
	}

	return saved, nil
}

// loadPlayerState reads the current entry, position, volume, and modes into saved. With no
// saved player state, saved is left unchanged.
//
// Parameters:
//   - ctx: cancellation for the query.
//   - db: the store to read.
//   - saved: the state to fill.
//
// Returns:
//   - error: a failed query.
func loadPlayerState(ctx context.Context, db *store.Store, saved *queue.Saved) error {
	var (
		current, positionMS, repeat int64
		shuffle                     bool
	)

	err := db.Read().QueryRowContext(ctx, `
		SELECT current_seq, position_ms, volume, repeat_mode, shuffle
		FROM player_state WHERE id = 1`).Scan(&current, &positionMS, &saved.Volume, &repeat,
		&shuffle)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil
	case err != nil:
		return fmt.Errorf("load player state: %w", err)
	default:
	}

	saved.Current = int(current) - 1
	saved.Position = time.Duration(positionMS) * time.Millisecond
	saved.Repeat = queue.Repeat(repeat)
	saved.Shuffle = shuffle

	return nil
}

// playOrder turns each item's play position into the list of item indexes in play order.
//
// Parameters:
//   - playPos: the play position of each item, by item index.
//
// Returns:
//   - []int: the item indexes, in play order.
func playOrder(playPos []int) []int {
	order := make([]int, 0, len(playPos))
	for i := range playPos {
		order = append(order, i)
	}

	slices.SortStableFunc(order, func(a, b int) int { return playPos[a] - playPos[b] })

	return order
}
