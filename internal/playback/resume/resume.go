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

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// saver saves the states of a subscription, holding back saves of the position alone. While the
// queue is unchanged, it writes the player state without the queue.
type saver struct {
	// lastSaved is when a state was last saved.
	lastSaved time.Time
	// db is the store to write.
	db *store.Store
	// saved is the player state the last whole save wrote, without its queue, which a save of
	// the player state alone updates.
	saved playback.Saved
	// last is the latest state received.
	last playback.State
	// interval is the least time between saves of the position alone.
	interval time.Duration
	// queueVersion is the version of the queue the last whole save wrote.
	queueVersion uint64
	// have reports whether any state was received.
	have bool
	// stored reports whether saved holds a whole save that succeeded.
	stored bool
}

const (
	// DefaultInterval is how often the position is saved while playing.
	DefaultInterval = 5 * time.Second
	// finalSaveTimeout bounds the save made after the context is canceled.
	finalSaveTimeout = 2 * time.Second
)

// queueInsert writes one queue row.
const queueInsert = `
	INSERT INTO queue (seq, play_pos, source, ref, title, artist, album, year,
		duration_ms, codec, bit_depth, sample_rate, bitrate, album_ref, disc,
		track_number, track_count, track_gain, track_peak, album_gain, album_peak, from_source,
		from_ref)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

// Save writes saved to the store, replacing what was there.
func Save(ctx context.Context, db *store.Store, saved *playback.Saved) error {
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

// savePlayer writes the player state of saved alone: the current entry, the position, the
// volume and the modes. The queue must be the one saved last.
//
// Parameters:
//   - ctx: cancellation for the write.
//   - db: the store to write.
//   - saved: the state to save.
//
// Returns:
//   - error: the write failure.
func savePlayer(ctx context.Context, db *store.Store, saved *playback.Saved) error {
	err := db.Write(ctx, func(tx *sql.Tx) error { return writePlayer(ctx, tx, saved) })
	if err != nil {
		return fmt.Errorf("save resume state: %w", err)
	}

	return nil
}

// writeQueue replaces the saved queue with the items of saved, by added order, each with the
// place it plays at.
//
// Parameters:
//   - ctx: cancellation for the writes.
//   - tx: the transaction to write in.
//   - saved: the state to save.
//
// Returns:
//   - error: the write failure.
func writeQueue(ctx context.Context, tx *sql.Tx, saved *playback.Saved) error {
	_, err := tx.ExecContext(ctx, "DELETE FROM queue")
	if err != nil {
		return fmt.Errorf("save queue: %w", err)
	}

	insert, err := tx.PrepareContext(ctx, queueInsert)
	if err != nil {
		return fmt.Errorf("save queue: %w", err)
	}

	defer insert.Close()

	// Rows are written by added order. play_pos records where each plays.
	playPos := make([]int, len(saved.Items)) //nolint:makezero // Filled by index, not append.
	for pos, i := range saved.Order {
		playPos[i] = pos
	}

	for i, item := range saved.Items {
		_, err = insert.ExecContext(ctx,
			i+1, playPos[i], item.Source, []byte(item.Ref), item.Title, item.Artist,
			item.Album, item.Year, item.Duration.Milliseconds(), item.Format.Codec,
			item.Format.BitDepth, item.Format.SampleRate, item.Format.Bitrate, item.AlbumRef,
			item.Disc, item.Number, item.TrackCount,
			nullFloat(item.Gain.TrackGain, item.Gain.TrackGainKnown),
			nullFloat(item.Gain.TrackPeak, item.Gain.TrackPeakKnown),
			nullFloat(item.Gain.AlbumGain, item.Gain.AlbumGainKnown),
			nullFloat(item.Gain.AlbumPeak, item.Gain.AlbumPeakKnown), item.From.Source, item.From.Ref)
		if err != nil {
			return fmt.Errorf("save queue: %w", err)
		}
	}

	return nil
}

// writePlayer writes the current entry, the position, the volume and the modes of saved.
//
// Parameters:
//   - ctx: cancellation for the write.
//   - tx: the transaction to write in.
//   - saved: the state to save.
//
// Returns:
//   - error: the write failure.
func writePlayer(ctx context.Context, tx *sql.Tx, saved *playback.Saved) error {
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

// Load reads the saved state. With nothing saved it returns an empty queue at full volume.
func Load(ctx context.Context, db *store.Store) (playback.Saved, error) {
	saved := playback.Saved{
		Items:    nil,
		Order:    nil,
		Current:  -1,
		Position: 0,
		Volume:   1,
		Repeat:   playback.RepeatOff,
		Shuffle:  false,
	}

	rows, err := db.Read().QueryContext(ctx,
		`SELECT play_pos, source, ref, title, artist, album, year, duration_ms, codec,
			bit_depth, sample_rate, bitrate, album_ref, disc, track_number, track_count, track_gain,
			track_peak, album_gain, album_peak, from_source, from_ref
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
			gain       [4]sql.NullFloat64
		)

		err = rows.Scan(&pos, &item.Source, &ref, &item.Title, &item.Artist, &item.Album,
			&item.Year, &durationMS, &item.Format.Codec, &item.Format.BitDepth,
			&item.Format.SampleRate, &item.Format.Bitrate, &item.AlbumRef, &item.Disc, &item.Number,
			&item.TrackCount, &gain[0], &gain[1], &gain[2], &gain[3], &item.From.Source, &item.From.Ref)
		if err != nil {
			return playback.Saved{}, fmt.Errorf("load queue: %w", err)
		}

		item.Ref = string(ref)
		item.Gain = playback.NewGain(nullable(gain[0]), nullable(gain[1]), nullable(gain[2]), nullable(gain[3]))
		item.Duration = time.Duration(durationMS) * time.Millisecond
		saved.Items = append(saved.Items, item)
		playPos = append(playPos, pos)
	}

	err = rows.Err()
	if err != nil {
		return playback.Saved{}, fmt.Errorf("load queue: %w", err)
	}

	saved.Order = playOrder(playPos)

	err = loadPlayerState(ctx, db, &saved)
	if err != nil {
		return playback.Saved{}, err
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
func loadPlayerState(ctx context.Context, db *store.Store, saved *playback.Saved) error {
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
	saved.Repeat = playback.Repeat(repeat)
	saved.Shuffle = shuffle

	return nil
}

// playOrder turns each item's play position into the list of item indexes in play order.
func playOrder(playPos []int) []int {
	order := make([]int, 0, len(playPos))
	for i := range playPos {
		order = append(order, i)
	}

	slices.SortStableFunc(order, func(a, b int) int { return playPos[a] - playPos[b] })

	return order
}

// Run saves the controller's state until ctx is canceled, then saves once more. Changes to the
// queue, the current entry or the transport are saved at once. The position is saved at most
// once per interval while playing.
func Run(ctx context.Context, ctrl *playback.Controller, db *store.Store, interval time.Duration) error {
	states, err := ctrl.Subscribe(ctx)
	if err != nil {
		if ctx.Err() == nil {
			return fmt.Errorf("subscribe: %w", err)
		}

		// Canceled before subscribing: still save the current state once.
		return saveCurrent(ctx, ctrl, db)
	}

	follower := saver{
		last: playback.State{},
		saved: playback.Saved{
			Items: nil, Order: nil, Current: -1, Position: 0, Volume: 0, Repeat: playback.RepeatOff, Shuffle: false,
		},
		lastSaved:    time.Time{},
		db:           db,
		interval:     interval,
		have:         false,
		stored:       false,
		queueVersion: 0,
	}

	err = follower.follow(ctx, states)
	if err != nil {
		return err
	}

	if !follower.have {
		return nil
	}

	// The subscription closes when ctx is canceled, so the last save needs its own deadline.
	final, cancel := context.WithTimeout(context.WithoutCancel(ctx), finalSaveTimeout)
	defer cancel()

	saved := follower.last.Saved()

	return Save(final, db, &saved)
}

// follow saves each state from states until the subscription closes. Changes other than the
// position are saved at once, and the position at most once per interval. States that arrive
// after ctx is canceled are only remembered.
//
// Parameters:
//   - ctx: cancellation for the saves.
//   - states: the controller's state subscription.
//
// Returns:
//   - error: a save that failed before ctx was canceled.
func (s *saver) follow(ctx context.Context, states <-chan playback.State) error {
	for state := range states {
		// After cancellation the final save writes the latest state.
		if ctx.Err() != nil {
			s.last, s.have = state, true

			continue
		}

		if s.have && !changed(&s.last, &state) && time.Since(s.lastSaved) < s.interval {
			s.last = state

			continue
		}

		err := s.save(ctx, &state)
		if err != nil && ctx.Err() == nil {
			return err
		}

		// A save cut short by cancellation is repeated by the final save.
		s.last, s.lastSaved, s.have = state, time.Now(), true
	}

	return nil
}

// save writes state: the player state alone when the queue is the one the last whole save
// wrote, which leaves the saved queue as it is, or else everything.
//
// Parameters:
//   - ctx: cancellation for the write.
//   - state: the state to save.
//
// Returns:
//   - error: the write failure.
func (s *saver) save(ctx context.Context, state *playback.State) error {
	if s.stored && state.QueueVersion == s.queueVersion {
		s.saved.Current = addedIndex(state)
		s.saved.Position, s.saved.Volume = state.Position, state.Volume
		s.saved.Repeat, s.saved.Shuffle = state.Repeat, state.Shuffle

		return savePlayer(ctx, s.db, &s.saved)
	}

	saved := state.Saved()

	s.stored = false

	err := Save(ctx, s.db, &saved)
	if err != nil {
		return err
	}

	// A save of the player state alone does not write the queue, so it need not be kept.
	saved.Items, saved.Order = nil, nil
	s.saved, s.queueVersion, s.stored = saved, state.QueueVersion, true

	return nil
}

// addedIndex returns where the current entry of state was added to the queue, as
// [playback.State.Saved] numbers it: entry IDs grow in the order entries are added, so it is
// the count of entries with a smaller ID.
//
// Parameters:
//   - state: the state.
//
// Returns:
//   - int: the index, or -1 when no entry is current.
func addedIndex(state *playback.State) int {
	index, found := 0, false

	for i := range state.Queue {
		switch id := state.Queue[i].ID; {
		case id < state.Current:
			index++
		case id == state.Current:
			found = true
		default:
		}
	}

	if !found {
		return -1
	}

	return index
}

// saveCurrent saves the controller's current state with a deadline of its own, for use after
// ctx is canceled.
func saveCurrent(ctx context.Context, ctrl *playback.Controller, db *store.Store) error {
	final, cancel := context.WithTimeout(context.WithoutCancel(ctx), finalSaveTimeout)
	defer cancel()

	state, err := ctrl.State(final)
	if err != nil {
		return fmt.Errorf("read state: %w", err)
	}

	saved := state.Saved()

	return Save(final, db, &saved)
}

// changed reports whether anything other than the position differs. The queue differs when its
// version does.
func changed(a, b *playback.State) bool {
	return a.Current != b.Current || a.Status != b.Status || a.Volume != b.Volume ||
		a.Repeat != b.Repeat || a.Shuffle != b.Shuffle || a.QueueVersion != b.QueueVersion
}

// nullFloat returns a value for a nullable column.
//
// Parameters:
//   - value: the value.
//   - known: whether the value is known.
//
// Returns:
//   - [sql.NullFloat64]: value, or NULL when it is not known.
func nullFloat(value float64, known bool) sql.NullFloat64 {
	return sql.NullFloat64{Float64: value, Valid: known}
}

// nullable returns a nullable column's value.
//
// Parameters:
//   - value: the column.
//
// Returns:
//   - *float64: the value, or nil for NULL.
func nullable(value sql.NullFloat64) *float64 {
	if !value.Valid {
		return nil
	}

	return &value.Float64
}
