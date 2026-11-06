// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Sealed counts what [Library.Seal] did.
type Sealed struct {
	// Moved is how many podcasts' feed addresses moved to the secrets store.
	Moved int
	// Left is how many podcasts' rows still hold an address with credentials.
	Left int
}

// guidRow is an episode's ID and GUID, as a private podcast's move reads them.
type guidRow struct {
	// guid is the GUID the row holds.
	guid string
	// id is the episode's ID.
	id int64
}

// Seal moves a podcast's feed address into the secrets store when its row still holds one with
// credentials, as [Private] tells. The row then keeps only what a private podcast's row keeps:
//   - what [Shown] shows of the address.
//   - no cover art address.
//   - no audio address of its episodes.
//   - a hash in place of each GUID that is an address.
//
// The episodes keep their details and how far they played. The rows are rewritten with SQLite's
// secure_delete on, which zeroes what they held. Then the database file is rebuilt and its log
// truncated, so the addresses leave the free space that earlier writes left them in. The backups
// taken before migrations, the *.bak files beside the database, still hold them.
//
// The secrets store opens only when there is something to move. When it does not open, the rows
// are left as they are and keep working, and the next Seal tries again. The store takes every
// address in one write, so the secrets file seals itself once. When the rows then fail to
// change, the store gets back what each item held before, so it keeps no address of a podcast
// whose row still holds it.
//
// Parameters:
//   - ctx: bounds opening the store, its calls, the write and the rebuild.
//
// Returns:
//   - Sealed: how many addresses moved, and how many are left.
//   - error: [ErrNoSecrets], [ErrTooLong], or the store, write or rebuild failure, none of
//     which shows an address.
func (l *Library) Seal(ctx context.Context) (Sealed, error) {
	all, err := List(ctx, l.db)
	if err != nil {
		return Sealed{Moved: 0, Left: 0}, err
	}

	open := slices.DeleteFunc(all, func(podcast Podcast) bool { return podcast.Private || !Private(podcast.FeedURL) })
	if len(open) == 0 {
		return Sealed{Moved: 0, Left: 0}, nil
	}

	creds, err := l.secretsStore(ctx)
	if err != nil {
		return Sealed{Moved: 0, Left: len(open)}, err
	}

	moving, addresses, errs := sealable(open)

	err = secrets.Replace(ctx, creds, addresses, func(ctx context.Context) error {
		return l.db.Write(ctx, func(tx *sql.Tx) error { return sealRows(ctx, tx, moving) })
	})
	if err != nil {
		errs = append(errs, fmt.Errorf("move private feeds: %w", err))

		return Sealed{Moved: 0, Left: len(open)}, errors.Join(errs...)
	}

	sealed := Sealed{Moved: len(moving), Left: len(open) - len(moving)}

	if len(moving) > 0 {
		errs = append(errs, l.db.Rewrite(ctx))
	}

	return sealed, errors.Join(errs...)
}

// sealable picks the podcasts whose full feed addresses can move to the secrets store, and
// names each address by its item.
//
// Parameters:
//   - open: the podcasts whose rows hold their addresses.
//
// Returns:
//   - []Podcast: the podcasts whose addresses can move.
//   - map[string]secrets.Secret: their full addresses by item name.
//   - []error: why each of the others cannot move, naming by title the podcast an address check
//     refuses.
func sealable(open []Podcast) ([]Podcast, map[string]secrets.Secret, []error) {
	moving := make([]Podcast, 0, len(open))
	addresses := make(map[string]secrets.Secret, len(open))

	var errs []error

	for _, podcast := range open {
		err := checkPrivate(podcast.FeedURL)
		if err != nil {
			errs = append(errs, fmt.Errorf("keep the feed's address of %s: %w", podcast.Title, err))

			continue
		}

		moving = append(moving, podcast)
		addresses[FeedItem(podcast.ID)] = secrets.New(podcast.FeedURL)
	}

	return moving, addresses, errs
}

// sealRows rewrites the rows of podcasts whose addresses the secrets store keeps now. The
// secure_delete setting is on for the length of the write, so SQLite zeroes the space the old
// values held.
//
// Parameters:
//   - ctx: bounds the write.
//   - tx: the write transaction.
//   - moving: the podcasts.
//
// Returns:
//   - error: the write failure.
func sealRows(ctx context.Context, tx *sql.Tx, moving []Podcast) error {
	if len(moving) == 0 {
		return nil
	}

	_, err := tx.ExecContext(ctx, `PRAGMA secure_delete = ON`)
	if err != nil {
		return fmt.Errorf("turn on secure delete: %w", err)
	}

	for i := range moving {
		err = sealPodcast(ctx, tx, &moving[i])
		if err != nil {
			break
		}
	}

	// The setting belongs to the connection, so it goes back off for the writes that follow.
	_, resetErr := tx.ExecContext(ctx, `PRAGMA secure_delete = OFF`)
	if resetErr != nil {
		resetErr = fmt.Errorf("turn off secure delete: %w", resetErr)
	}

	return errors.Join(err, resetErr)
}

// sealPodcast rewrites one podcast's row and its episodes' rows as a private podcast's. Another
// episode of the podcast can already have an episode's sealed GUID. To a private feed that is the
// same episode, as a refresh would find it, so its row goes.
//
// Parameters:
//   - ctx: bounds the write.
//   - tx: the write transaction.
//   - podcast: the podcast, whose FeedURL is its full address.
//
// Returns:
//   - error: the write failure.
func sealPodcast(ctx context.Context, tx *sql.Tx, podcast *Podcast) error {
	_, err := tx.ExecContext(ctx, `UPDATE podcasts SET feed_url = ?, image_url = '', private = 1 WHERE id = ?`,
		keptAddress(podcast.FeedURL), podcast.ID)
	if err != nil {
		return fmt.Errorf("move a feed's address: %w", err)
	}

	_, err = tx.ExecContext(ctx, `UPDATE episodes SET enclosure_url = '' WHERE podcast_id = ?`, podcast.ID)
	if err != nil {
		return fmt.Errorf("move the episodes' addresses: %w", err)
	}

	rows, err := episodeGUIDs(ctx, tx, podcast.ID)
	if err != nil {
		return err
	}

	// The GUIDs that stay as they are are taken first, so no new one lands on them.
	seen := make(map[string]bool, len(rows))
	for _, row := range rows {
		if sealGUID(row.guid) == row.guid {
			seen[row.guid] = true
		}
	}

	for _, row := range rows {
		guid := sealGUID(row.guid)
		if guid == row.guid {
			continue
		}

		statement, args := `UPDATE episodes SET guid = ? WHERE id = ?`, []any{guid, row.id}
		if seen[guid] {
			statement, args = `DELETE FROM episodes WHERE id = ?`, []any{row.id}
		}

		seen[guid] = true

		_, err = tx.ExecContext(ctx, statement, args...)
		if err != nil {
			return fmt.Errorf("move an episode's address: %w", err)
		}
	}

	return nil
}

// episodeGUIDs reads the IDs and GUIDs of a podcast's episodes, oldest row first.
//
// Parameters:
//   - ctx: bounds the query.
//   - tx: the write transaction.
//   - podcastID: the podcast's ID.
//
// Returns:
//   - []guidRow: the episodes.
//   - error: the query failure.
func episodeGUIDs(ctx context.Context, tx *sql.Tx, podcastID int64) ([]guidRow, error) {
	found, err := store.Rows(ctx, tx, func(rows *sql.Rows) (guidRow, error) {
		var row guidRow

		scanErr := rows.Scan(&row.id, &row.guid)
		if scanErr != nil {
			return guidRow{}, fmt.Errorf("read episode: %w", scanErr)
		}

		return row, nil
	}, `SELECT id, guid FROM episodes WHERE podcast_id = ? ORDER BY id`, podcastID)
	if err != nil {
		return nil, fmt.Errorf("read episodes: %w", err)
	}

	return found, nil
}
