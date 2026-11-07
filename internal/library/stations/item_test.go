// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestItem covers a station's queue item:
//   - played by the radio source from its stream URL.
//   - titled with its name.
//   - carrying the codec and bitrate known of its stream.
func TestItem(t *testing.T) {
	t.Parallel()

	item := Item("FIP", "https://fip.example/fip.aac", "AAC", 192)

	assert.Equal(t, queue.Item{
		Source: source.RadioKey, Ref: "https://fip.example/fip.aac", Title: "FIP", Artist: "", Album: "",
		AlbumRef: "", Genre: "", From: catalog.Origin{Source: "", Ref: ""},
		Format: audio.Format{Codec: "AAC", BitDepth: 0, SampleRate: 0, Bitrate: 192}, Gain: audio.Gain{},
		Year: 0, Disc: 0, Number: 0, TrackCount: 0, Duration: 0,
	}, item)
}
