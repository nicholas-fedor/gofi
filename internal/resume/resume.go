// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package resume saves the queue and position so the next gofi continues where the last one
// stopped, including after a crash.
package resume

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/store"
)

const (
	// DefaultInterval is how often the position is saved while playing.
	DefaultInterval = 5 * time.Second
	// finalSaveTimeout bounds the save made after the context is canceled.
	finalSaveTimeout = 2 * time.Second
)

// Save writes saved to the store, replacing what was there.
func Save(ctx context.Context, db *store.Store, saved *playback.Saved) error {
	return db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "DELETE FROM queue")
		if err != nil {
			return fmt.Errorf("save queue: %w", err)
		}

		// Rows are written by added order. play_pos records where each plays.
		playPos := make([]int, len(saved.Items))
		for pos, i := range saved.Order {
			playPos[i] = pos
		}

		for i, item := range saved.Items {
			_, err = tx.ExecContext(ctx, `
				INSERT INTO queue (seq, play_pos, source, ref, title, artist, album, year,
					duration_ms)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				i+1, playPos[i], item.Source, []byte(item.Ref), item.Title, item.Artist,
				item.Album, item.Year, item.Duration.Milliseconds())
			if err != nil {
				return fmt.Errorf("save queue: %w", err)
			}
		}

		_, err = tx.ExecContext(ctx, `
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
	})
}

// Load reads the saved state. With nothing saved it returns an empty queue at full volume.
func Load(ctx context.Context, db *store.Store) (playback.Saved, error) {
	saved := playback.Saved{Current: -1, Volume: 1}

	rows, err := db.Read().QueryContext(ctx,
		`SELECT play_pos, source, ref, title, artist, album, year, duration_ms
		 FROM queue ORDER BY seq`)
	if err != nil {
		return playback.Saved{}, fmt.Errorf("load queue: %w", err)
	}

	defer rows.Close()

	var playPos []int

	for rows.Next() {
		var (
			item       playback.Item
			ref        []byte
			pos        int
			durationMS int64
		)

		err = rows.Scan(&pos, &item.Source, &ref, &item.Title, &item.Artist, &item.Album,
			&item.Year, &durationMS)
		if err != nil {
			return playback.Saved{}, fmt.Errorf("load queue: %w", err)
		}

		item.Ref = string(ref)
		item.Duration = time.Duration(durationMS) * time.Millisecond
		saved.Items = append(saved.Items, item)
		playPos = append(playPos, pos)
	}

	err = rows.Err()
	if err != nil {
		return playback.Saved{}, fmt.Errorf("load queue: %w", err)
	}

	saved.Order = playOrder(playPos)

	var (
		current, positionMS, repeat int64
		shuffle                     bool
	)

	err = db.Read().QueryRowContext(ctx, `
		SELECT current_seq, position_ms, volume, repeat_mode, shuffle
		FROM player_state WHERE id = 1`).Scan(&current, &positionMS, &saved.Volume, &repeat,
		&shuffle)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return saved, nil
	case err != nil:
		return playback.Saved{}, fmt.Errorf("load player state: %w", err)
	}

	saved.Current = int(current) - 1
	saved.Position = time.Duration(positionMS) * time.Millisecond
	saved.Repeat = playback.Repeat(repeat)
	saved.Shuffle = shuffle

	return saved, nil
}

// playOrder turns each item's play position into the list of item indexes in play order.
func playOrder(playPos []int) []int {
	order := make([]int, len(playPos))
	for i := range order {
		order[i] = i
	}

	slices.SortStableFunc(order, func(a, b int) int { return playPos[a] - playPos[b] })

	return order
}

// Run saves the controller's state until ctx is canceled, then saves once more. Changes to the
// queue, the current entry or the transport are saved at once. The position is saved at most
// once per interval while playing.
func Run(
	ctx context.Context,
	ctrl *playback.Controller,
	db *store.Store,
	interval time.Duration,
) error {
	states, err := ctrl.Subscribe(ctx)
	if err != nil {
		if ctx.Err() == nil {
			return err
		}

		// Canceled before subscribing: still save the current state once.
		return saveCurrent(ctx, ctrl, db)
	}

	var (
		last      playback.State
		lastSaved time.Time
		have      bool
	)

	for state := range states {
		// After cancellation the final save below writes the latest state.
		if ctx.Err() != nil {
			last, have = state, true

			continue
		}

		if have && !changed(&last, &state) && time.Since(lastSaved) < interval {
			last = state

			continue
		}

		saved := state.Saved()

		err = Save(ctx, db, &saved)
		if err != nil && ctx.Err() == nil {
			return err
		}

		// A save cut short by cancellation is repeated by the final save.
		last, lastSaved, have = state, time.Now(), true
	}

	if !have {
		return nil
	}

	// The subscription closes when ctx is canceled, so the last save needs its own deadline.
	final, cancel := context.WithTimeout(context.WithoutCancel(ctx), finalSaveTimeout)
	defer cancel()

	saved := last.Saved()

	return Save(final, db, &saved)
}

// saveCurrent saves the controller's current state with a deadline of its own, for use after
// ctx is canceled.
func saveCurrent(ctx context.Context, ctrl *playback.Controller, db *store.Store) error {
	final, cancel := context.WithTimeout(context.WithoutCancel(ctx), finalSaveTimeout)
	defer cancel()

	state, err := ctrl.State(final)
	if err != nil {
		return err
	}

	saved := state.Saved()

	return Save(final, db, &saved)
}

// changed reports whether anything other than the position differs.
func changed(a, b *playback.State) bool {
	return a.Current != b.Current || a.Status != b.Status || a.Volume != b.Volume ||
		a.Repeat != b.Repeat || a.Shuffle != b.Shuffle ||
		!slices.Equal(a.Queue, b.Queue)
}
