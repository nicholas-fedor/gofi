// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources/radio"
	"github.com/nicholas-fedor/gofi/internal/sources/radio/browser"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Clicker tells the station directory that the user started a station.
type Clicker interface {
	// Click counts a start of the station with a UUID.
	Click(ctx context.Context, id string) error
}

// Subscriber streams playback snapshots.
type Subscriber interface {
	// Subscribe delivers the latest snapshot until ctx is canceled, then closes the channel.
	Subscribe(ctx context.Context) (<-chan playback.State, error)
}

// clickTimeout bounds telling the directory of one start, so a slow directory does not hold up
// the next.
const clickTimeout = 10 * time.Second

// The radio-browser.info client counts the starts, and the playback controller shows them.
var (
	_ Clicker    = (*browser.Client)(nil)
	_ Subscriber = (*playback.Controller)(nil)
)

// SendClicks tells radio-browser.info each time the user starts a station added from there, or
// one played straight from it that picks remembers, as the directory asks, until ctx ends or
// player stops. A start is a station's queue entry heard while playing: pausing and resuming
// it, or its stream redialing, starts nothing, while stopping and playing it again, or playing
// it anew, does. A stream opened ahead of time for gapless playback is not a start, since nobody
// hears it yet, and neither is a station still opening, which may never open. The clicks are
// sent one at a time on the caller's goroutine, off the audio path
// and the controller's, and a click that fails is logged at debug level and dropped.
//
// Parameters:
//   - ctx: ends the clicks.
//   - db: the database whose stations hold their UUIDs.
//   - player: the playback controller.
//   - clicker: tells the directory, usually a [browser.Client].
//   - picks: the stations played from the directory without being added, or nil for none.
//   - log: the logger for clicks that fail.
func SendClicks(
	ctx context.Context, db *store.Store, player Subscriber, clicker Clicker, picks *Picks, log *zerolog.Logger,
) {
	states, err := player.Subscribe(ctx)
	if err != nil {
		return
	}

	// started is the entry whose start was handled last, or 0 while nothing plays.
	var started uint64

	for state := range states {
		switch {
		case state.Status == playback.StatusStopped:
			started = 0
		case !state.Heard() || state.Current == 0 || state.Current == started:
			// Nothing started: playback is paused, the entry still opens, or the same entry plays
			// on.
		default:
			started = state.Current

			err = click(ctx, db, clicker, picks, &state)
			if err != nil && ctx.Err() == nil {
				log.Debug().Err(err).Msg("could not tell radio-browser the station started")
			}
		}
	}
}

// UUIDOf returns the radio-browser.info ID of a station with a stream URL.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the database.
//   - rawURL: the stream URL.
//
// Returns:
//   - string: the UUID, or "" when no station with that stream came from radio-browser.
//   - error: the query failure.
func UUIDOf(ctx context.Context, db *store.Store, rawURL string) (string, error) {
	var id string

	err := db.Read().QueryRowContext(ctx, `SELECT uuid FROM radio_stations WHERE url = ? AND uuid IS NOT NULL
		ORDER BY id LIMIT 1`, rawURL).Scan(&id)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "", nil
	case err != nil:
		return "", fmt.Errorf("find the station's id: %w", err)
	default:
		return id, nil
	}
}

// click tells the directory of the start of the current entry, when it is a station added from
// the directory, or one played straight from it.
//
// Parameters:
//   - ctx: bounds the lookup and the click.
//   - db: the database.
//   - clicker: tells the directory.
//   - picks: the stations played from the directory without being added, or nil.
//   - state: the snapshot whose current entry started.
//
// Returns:
//   - error: the lookup or click failure.
func click(ctx context.Context, db *store.Store, clicker Clicker, picks *Picks, state *playback.State) error {
	i := state.Index()
	if i < 0 || state.Queue[i].Item.Source != radio.Name {
		return nil
	}

	ref := state.Queue[i].Item.Ref

	id, err := UUIDOf(ctx, db, ref)
	if err != nil {
		return err
	}

	if id == "" {
		id = picks.id(ref)
	}

	if id == "" {
		return nil
	}

	clickCtx, cancel := context.WithTimeout(ctx, clickTimeout)
	defer cancel()

	return clicker.Click(clickCtx, id) //nolint:wrapcheck // The client's errors say what failed.
}
