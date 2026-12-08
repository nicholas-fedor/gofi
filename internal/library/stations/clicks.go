// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Clicker tells the station directory that the user started a station.
type Clicker interface {
	// Click counts a start of the station with a UUID.
	Click(ctx context.Context, id string) error
}

// clickTimeout bounds telling the directory of one start, so a slow directory does not hold up
// the next.
const clickTimeout = 10 * time.Second

// The radio-browser.info client counts the starts.
var _ Clicker = (*directory.Client)(nil)

// SendClicks tells radio-browser.info each time the user starts a station, as the directory asks.
// It does so for a station added from there, and for one played straight from it that picks
// remembers. It runs until ctx ends or player stops.
//
// A start is a station's queue entry heard while playing. Pausing and resuming it starts
// nothing, and neither does its stream redialing. Stopping and playing it again is a start, and
// so is playing it anew. A stream opened ahead of time for gapless playback is not a start,
// since nobody hears it yet. Nor is a station still opening, which may never open.
//
// The radio.report_clicks setting, read at each start of a station, turns the clicks off. A start
// whose setting does not read sends nothing. Each click goes on a goroutine of its own, off the
// audio path and the controller's. A slow directory then never hides the snapshots that come
// meanwhile. SendClicks returns once the clicks in flight end. A click that fails is logged at
// debug level and dropped.
//
// Parameters:
//   - ctx: ends the clicks.
//   - db: the database whose stations hold their UUIDs.
//   - player: the playback controller.
//   - clicker: tells the directory, such as a [directory.Client].
//   - picks: the stations played from the directory without being added, or nil for none.
//   - cfg: the settings, whose radio.report_clicks says whether to tell the directory.
//   - log: the logger for clicks that fail.
func SendClicks(
	ctx context.Context, db *store.Store, player playback.Subscriber, clicker Clicker, picks *Picks,
	cfg settings.Reader, log *zerolog.Logger,
) {
	states, err := player.Subscribe(ctx)
	if err != nil {
		return
	}

	// started is the entry whose start was handled last, or 0 while nothing plays.
	var started uint64

	var clicks sync.WaitGroup

	defer clicks.Wait()

	for state := range states {
		switch {
		case state.Status == playback.StatusStopped:
			started = 0
		case !state.Heard() || state.Current == 0 || state.Current == started:
			// This snapshot is not a start. Playback is paused or the entry still opens. Or the
			// same entry plays on.
		default:
			started = state.Current

			clicks.Go(func() {
				err := click(ctx, db, clicker, picks, cfg, &state)
				if err != nil && ctx.Err() == nil {
					log.Debug().Err(err).Msg("could not tell radio-browser the station started")
				}
			})
		}
	}
}

// uuidOf returns the radio-browser.info ID of a station with a stream URL.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the database.
//   - rawURL: the stream URL.
//
// Returns:
//   - string: the UUID, or "" when no station with that stream came from radio-browser.
//   - error: the query failure.
func uuidOf(ctx context.Context, db *store.Store, rawURL string) (string, error) {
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

// click tells the directory of the start of the current entry. It does so when the entry is a
// station added from the directory or played straight from it, and the radio.report_clicks
// setting is on.
//
// Parameters:
//   - ctx: bounds the read, the lookup and the click.
//   - db: the database.
//   - clicker: tells the directory.
//   - picks: the stations played from the directory without being added, or nil.
//   - cfg: the settings.
//   - state: the snapshot whose current entry started.
//
// Returns:
//   - error: the read, lookup or click failure.
func click(
	ctx context.Context, db *store.Store, clicker Clicker, picks *Picks, cfg settings.Reader, state *playback.State,
) error {
	i := state.Index()
	if i < 0 || state.Queue[i].Item.Source != source.RadioKey {
		return nil
	}

	on, err := settings.Get(ctx, cfg, settings.ReportClicks)
	if err != nil {
		return fmt.Errorf("read %s: %w", settings.ReportClicks.Name(), err)
	}

	if !on {
		return nil
	}

	ref := state.Queue[i].Item.Ref

	id, err := uuidOf(ctx, db, ref)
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
