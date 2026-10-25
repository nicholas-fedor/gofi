// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/radio"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Player takes what a station's stream says about itself into the playback state.
type Player interface {
	// SetStream records what the stream of source's item ref said about itself.
	SetStream(ctx context.Context, source, ref string, stream media.Live) error
}

// The playback controller shows what each stream says.
var _ Player = (*playback.Controller)(nil)

// Fill records what a station's stream said about itself in the details that are still unknown
// for every station with that stream URL. Details the user gave, or an earlier report filled,
// stay as they are.
//
// Parameters:
//   - ctx: bounds the write.
//   - db: the database.
//   - rawURL: the stream URL.
//   - stream: what the stream said.
//
// Returns:
//   - error: the write failure.
func Fill(ctx context.Context, db *store.Store, rawURL string, stream media.Live) error {
	// Whether the bitrate varies follows from the codec, so it is known only with the codec.
	var variable any

	if stream.Format.Codec != "" {
		variable = stream.Variable
	}

	err := db.Write(ctx, func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx, `
			UPDATE radio_stations SET
				genre = coalesce(genre, nullif(?, '')),
				codec = coalesce(codec, nullif(?, '')),
				kbps = coalesce(kbps, nullif(?, 0)),
				variable = coalesce(variable, ?),
				description = coalesce(description, nullif(?, ''))
			WHERE url = ?`,
			cut(stream.Genre, maxName), cut(stream.Format.Codec, maxName), max(stream.Format.Bitrate, 0),
			variable, cut(stream.Description, maxText), rawURL)
		if execErr != nil {
			return fmt.Errorf("update: %w", execErr)
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("fill station details: %w", err)
	}

	return nil
}

// ForwardStreams hands what each station's stream says about itself as it opens to player, and
// fills the station's unknown details with it, until ctx ends or player stops. The details are
// filled first, so a station list read again on the snapshot that follows shows them.
//
// Parameters:
//   - ctx: ends the forwarding.
//   - db: the database whose stations are filled.
//   - streams: the report box the radio source fills.
//   - player: takes each report into the playback state.
//   - log: the logger for fills that fail.
func ForwardStreams(
	ctx context.Context, db *store.Store, streams *radio.Streams, player Player, log *zerolog.Logger,
) {
	for {
		ref, stream, ok := streams.Next(ctx)
		if !ok {
			return
		}

		// A failed fill leaves the details unknown, and the stream still plays.
		err := Fill(ctx, db, ref, stream)
		if err != nil && ctx.Err() == nil {
			log.Warn().Err(err).Msg("could not record what the station's stream reported")
		}

		// A player that takes no more commands has stopped, and the run is ending.
		err = player.SetStream(ctx, sources.RadioKey, ref, stream)
		if err != nil {
			return
		}
	}
}

// cut shortens text to at most limit characters.
//
// Parameters:
//   - text: the text.
//   - limit: the most characters kept.
//
// Returns:
//   - string: the text, cut.
func cut(text string, limit int) string {
	kept := 0

	for at := range text {
		if kept == limit {
			return text[:at]
		}

		kept++
	}

	return text
}
