// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Item returns the queue item that plays a station from its stream URL. The Radio view, the
// remote control's radio.play and the plays of a favorite station build it this way.
//
// Parameters:
//   - name: the station's name, which titles the item.
//   - rawURL: the stream URL.
//   - codec: the stream's codec label, or "".
//   - kbps: the stream's bitrate in kilobits per second, or 0.
//
// Returns:
//   - playback.Item: the item, with the codec and bitrate known of its stream.
func Item(name, rawURL, codec string, kbps int) playback.Item {
	return playback.Item{
		Source: source.RadioKey, Ref: rawURL, Title: name, Artist: "", Album: "", AlbumRef: "", Genre: "",
		From:   catalog.Origin{Source: "", Ref: ""},
		Format: audio.Format{Codec: codec, BitDepth: 0, SampleRate: 0, Bitrate: kbps}, Gain: audio.Gain{},
		Year: 0, Disc: 0, Number: 0, TrackCount: 0, Duration: 0,
	}
}
