// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package history

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Play is one time an entry was heard long enough to count.
type Play struct {
	// Started is when the entry was first heard, to the second.
	Started time.Time
	// Source is the key of the source it played from, such as local, subsonic:3, podcast, or radio.
	Source string
	// Ref identifies it within its source by its ref in the queue or a station's ID. It is "" for a
	// station the user did not add and for a ref that was an address.
	Ref string
	// Title is the track's or episode's title, or the station's name.
	Title string
	// Artist is the artist, or "" when unknown.
	Artist string
	// ArtistRef is the album artist's ref in its source, or "" when unknown.
	ArtistRef string
	// Album is the album, or "" when unknown.
	Album string
	// AlbumRef is the album's ref in its source, or "" when unknown.
	AlbumRef string
	// StreamTitle is what a station's stream said was on air when the play counted, or "".
	StreamTitle string
	// ID orders the plays, with a higher ID for a later play.
	ID int64
	// Year is the release year, or 0 when unknown.
	Year int
	// Duration is the entry's length, or 0 when unknown, such as for a station.
	Duration time.Duration
	// Heard is how long the entry had been heard when the play counted.
	Heard time.Duration
}

// Heard is a play the follower found.
type Heard struct {
	// Started is when the entry was first heard.
	Started time.Time
	// StreamTitle is what a station's stream said was on air when the play counted, or "".
	StreamTitle string
	// Item is the queue entry's item, which for a station is its stream address.
	Item queue.Item
	// Heard is how long the entry had been heard when the play counted.
	Heard time.Duration
}

// Key identifies what a play played.
type Key struct {
	// Source is the key of the source.
	Source string
	// Ref identifies the item within its source by a queue item's ref or a station's ID.
	Ref string
}

// Log keeps the plays of a database, which the running gofi's follower records. A command clears
// them through the running gofi while it runs, or under the instance lock without it.
type Log struct {
	// db is the database.
	db *store.Store
	// changed hears of each change the log makes.
	changed func()
	// since tells when a source began to give the library it gives now, by the source's key.
	since func(key string) time.Time
	// keep is the most plays kept.
	keep int
}

// keepPlays is the most plays the history keeps, the oldest going as new ones arrive.
const keepPlays = 10_000

// addressMark is what every address a ref could hold contains, as a scheme's end.
const addressMark = "://"

// NewLog returns the plays of db.
//
// Parameters:
//   - db: the database.
//
// Returns:
//   - *Log: the plays.
func NewLog(db *store.Store) *Log {
	return &Log{db: db, changed: func() {}, since: func(string) time.Time { return time.Time{} }, keep: keepPlays}
}

// Clear deletes every play and every item's play count, in one transaction.
//
// Parameters:
//   - ctx: bounds the write.
//
// Returns:
//   - int: how many plays there were.
//   - error: the write failure.
func (l *Log) Clear(ctx context.Context) (int, error) {
	var cleared int64

	err := l.db.Write(ctx, func(tx *sql.Tx) error {
		var execErr error

		cleared, execErr = store.Affected(ctx, tx, `DELETE FROM plays`)
		if execErr != nil {
			return fmt.Errorf("delete plays: %w", execErr)
		}

		_, execErr = tx.ExecContext(ctx, `DELETE FROM play_counts`)
		if execErr != nil {
			return fmt.Errorf("delete play counts: %w", execErr)
		}

		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("clear history: %w", err)
	}

	if cleared > 0 {
		l.changed()
	}

	return int(cleared), nil
}

// OnChange names what hears of each change the log makes, such as the TUI, which lists the plays
// again, and is called before the log is used.
//
// Parameters:
//   - changed: hears of each change.
func (l *Log) OnChange(changed func()) {
	l.changed = changed
}

// Record keeps a play, adds it to its item's play count, and deletes the oldest plays past the most
// kept, in one transaction.
//
// A station's play keeps the ID and name of the station the user added with its stream's address,
// or no ref for a station the user did not add, and never the address. Any other ref that is an
// address is kept as "". A play that keeps no ref adds to no play count, and neither does one from before the
// source changed its library.
//
// Parameters:
//   - ctx: bounds the lookup and the write.
//   - heard: the play.
//
// Returns:
//   - error: the lookup or write failure.
func (l *Log) Record(ctx context.Context, heard *Heard) error {
	item := heard.Item
	ref, title := safeRef(item.Ref), item.Title

	if item.Source == source.RadioKey {
		station, err := stations.FindURL(ctx, l.db, item.Ref)

		switch {
		case err == nil:
			ref, title = strconv.FormatInt(station.ID, 10), station.Name
		case errors.Is(err, stations.ErrNotAdded):
			ref = ""
		default:
			return fmt.Errorf("record play: %w", err)
		}
	}

	err := l.db.Write(ctx, func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx, `INSERT INTO plays (source, ref, title, artist, artist_ref, album, album_ref,
			year, duration_ms, stream_title, started, heard_ms) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			item.Source, []byte(ref), title, item.Artist, safeRef(item.ArtistRef), item.Album, safeRef(item.AlbumRef),
			item.Year,
			item.Duration.Milliseconds(), heard.StreamTitle, heard.Started.Unix(), heard.Heard.Milliseconds())
		if execErr != nil {
			return fmt.Errorf("insert play: %w", execErr)
		}

		execErr = l.count(ctx, tx, heard, ref)
		if execErr != nil {
			return execErr
		}

		// Only the newest plays remain. The statement deletes the first play past the most kept and
		// each play with a lower ID.
		_, execErr = tx.ExecContext(ctx, `DELETE FROM plays
			WHERE id <= (SELECT id FROM plays ORDER BY id DESC LIMIT 1 OFFSET ?)`, l.keep)
		if execErr != nil {
			return fmt.Errorf("prune plays: %w", execErr)
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("record play: %w", err)
	}

	l.changed()

	return nil
}

// UseSince names what tells when a source began to give the library it gives now, and is called before the log
// is used. The counts from before then are of another library's items. A log without it takes every source to
// give one library.
//
// Parameters:
//   - since: returns the time by the source's key, or the zero time for a source that never changed.
func (l *Log) UseSince(since func(key string) time.Time) {
	l.since = since
}

// count adds a play to its item's play count. A play that keeps no ref, and one from before the source changed
// its library, adds to none.
//
// A play with an album ref files the count under that album. A play without one leaves the count under the album
// it has. A count from before the source changed its library starts over.
//
// Parameters:
//   - ctx: bounds the statement.
//   - tx: the write transaction.
//   - heard: the play.
//   - ref: the ref the play keeps, or "".
//
// Returns:
//   - error: the write failure.
func (l *Log) count(ctx context.Context, tx *sql.Tx, heard *Heard, ref string) error {
	since := l.since(heard.Item.Source)
	if ref == "" || heard.Started.Before(since) {
		return nil
	}

	_, err := tx.ExecContext(ctx, `INSERT INTO play_counts (source, ref, plays, last, album_ref)
		VALUES (?, ?, 1, ?, ?)
		ON CONFLICT (source, ref) DO UPDATE SET
			plays = CASE WHEN last < ? THEN 1 ELSE plays + 1 END, last = max(last, excluded.last),
			album_ref = CASE WHEN excluded.album_ref = '' THEN album_ref ELSE excluded.album_ref END`,
		heard.Item.Source, []byte(ref), heard.Started.Unix(), safeRef(heard.Item.AlbumRef),
		store.SecondsOf(since))
	if err != nil {
		return fmt.Errorf("count play: %w", err)
	}

	return nil
}

// safeRef returns a ref a play keeps.
//
// Parameters:
//   - ref: the ref.
//
// Returns:
//   - string: ref, or "" when it is an address.
func safeRef(ref string) string {
	if strings.Contains(ref, addressMark) {
		return ""
	}

	return ref
}
