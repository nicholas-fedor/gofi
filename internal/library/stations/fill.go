// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Recorder fills the unknown details of stations from what their streams say as they open.
type Recorder struct {
	// db holds the stations.
	db *store.Store
	// log receives the fills that fail.
	log *zerolog.Logger
}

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
func Fill(ctx context.Context, db *store.Store, rawURL string, stream audio.Live) error {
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

// NewRecorder returns what fills the details of the stations in db.
//
// Parameters:
//   - db: the database whose stations are filled.
//   - log: receives the fills that fail.
//
// Returns:
//   - *Recorder: the recorder, which the open path hands each live stream's report.
func NewRecorder(db *store.Store, log *zerolog.Logger) *Recorder {
	return &Recorder{db: db, log: log}
}

// Record fills the unknown details of the stations whose stream item plays, when item is a
// station. It fills them from what its stream said as it opened. It runs before the stream's
// details reach the playback state. A station list read again on the snapshot that shows them
// then shows them too. A failed fill is logged and leaves the details unknown. The stream plays
// either way.
//
// Parameters:
//   - ctx: bounds the fill.
//   - item: the item whose stream opened.
//   - live: what the stream said about itself.
func (r *Recorder) Record(ctx context.Context, item *queue.Item, live audio.Live) {
	if item.Source != source.RadioKey {
		return
	}

	err := Fill(ctx, r.db, item.Ref, live)
	if err != nil && ctx.Err() == nil {
		r.log.Warn().Err(err).Msg("could not record what the station's stream reported")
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
