// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"context"
	"database/sql"
	"fmt"
	"slices"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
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

// IsStation reports whether a queue item is a radio station's stream, as [Item] queues one. Such
// an item has no length and is marked by its station.
//
// Parameters:
//   - item: the item.
//
// Returns:
//   - bool: whether the item comes from internet radio.
func IsStation(item *queue.Item) bool {
	return item.Source == source.RadioKey
}

// PlaysStream reports whether a queue item plays a station from its stream address, as [Item]
// queues one. The zero item plays no station.
//
// Parameters:
//   - item: the item, such as the current one.
//   - rawURL: the station's stream address.
//
// Returns:
//   - bool: whether the item streams the address.
func PlaysStream(item *queue.Item, rawURL string) bool {
	return item.Ref != "" && item.Ref == rawURL
}

// PlaysNamed reports whether a queue item plays the station with a name. A favorite or a play
// has its station's ID, which the item does not have, and is matched to the item by the station's
// name. The item plays it when it is a radio item titled by the station's name, as [Item] titles
// it.
//
// Parameters:
//   - item: the item, such as the current one.
//   - name: the station's name.
//
// Returns:
//   - bool: whether the item plays the station.
func PlaysNamed(item *queue.Item, name string) bool {
	return IsStation(item) && item.Title == name
}

// Failed returns the stations a playback snapshot's error names as failing to open or play.
//
// Parameters:
//   - st: the snapshot.
//
// Returns:
//   - []string: the stations' stream addresses, in the error's order.
//   - bool: whether the error lists an entry, and every entry it lists is a station still in the
//     queue.
func Failed(st *playback.State) ([]string, bool) {
	ids := queue.Failed(st.Err)
	streams := make([]string, 0, len(ids))

	for _, id := range ids {
		at := slices.IndexFunc(st.Queue, func(entry queue.Entry) bool { return entry.ID == id })
		if at >= 0 && st.Queue[at].Item.Source == source.RadioKey {
			streams = append(streams, st.Queue[at].Item.Ref)
		}
	}

	return streams, len(ids) > 0 && len(streams) == len(ids)
}

// Current returns the current entry's item, as the queue holds it, when it plays a radio station.
// The item has the station's name in its title rather than what its stream says is on air.
//
// Parameters:
//   - st: the playback state.
//
// Returns:
//   - queue.Item: the station's item, or the zero item.
//   - bool: whether a radio station is current.
func Current(st *playback.State) (queue.Item, bool) {
	item, ok := st.CurrentItem()
	if !ok || !IsStation(&item) {
		return queue.Item{}, false
	}

	return item, true
}

// fill records what a station's stream said about itself in the details that are still unknown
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
func fill(ctx context.Context, db *store.Store, rawURL string, stream audio.Live) error {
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
// details are in the playback state. A station list read again on the snapshot that shows them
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

	err := fill(ctx, r.db, item.Ref, live)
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

// Item returns the queue item that plays a station from its stream URL. The Radio view, the
// remote control's radio.play and the plays of a favorite station build it this way.
//
// Parameters:
//   - name: the station's name, which titles the item.
//   - rawURL: the stream URL.
//   - codec: the stream's codec label, or "".
//   - logo: the link to the station's logo, or "".
//   - kbps: the stream's bitrate in kilobits per second, or 0.
//
// Returns:
//   - queue.Item: the item, with the codec and bitrate known of its stream. Its AlbumRef is the
//     logo, which the radio source fetches as the item's cover.
func Item(name, rawURL, codec, logo string, kbps int) queue.Item {
	return queue.Item{
		Source: source.RadioKey, Ref: rawURL, Title: name, Artist: "", ArtistRef: "", Album: "",
		AlbumRef: logo, Genre: "",
		From:   catalog.Origin{Source: "", Ref: ""},
		Format: audio.Format{Codec: codec, BitDepth: 0, SampleRate: 0, Bitrate: kbps}, Gain: audio.Gain{},
		Year: 0, Disc: 0, Number: 0, TrackCount: 0, Duration: 0,
	}
}
