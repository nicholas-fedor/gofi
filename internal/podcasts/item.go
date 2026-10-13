// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
)

// SourceName names the podcast source in queue items, where an episode's ref is its ID.
const SourceName = "podcast"

// ErrBadRef is returned for a queue item's ref that is no episode's ID.
var ErrBadRef = errors.New("not an episode reference")

// Item returns the queue item that plays an episode: its ref is the episode's ID, which holds no
// address, its album is the podcast, and its artist is the podcast's author.
//
// Parameters:
//   - podcast: the episode's podcast.
//   - episode: the episode.
//
// Returns:
//   - playback.Item: the item.
func Item(podcast *Podcast, episode *Episode) playback.Item {
	codec := ""
	if ext, ok := httpx.AudioExtension(episode.EnclosureType); ok {
		codec = audio.CodecLabel("episode" + ext)
	}

	year := 0
	if !episode.Published.IsZero() {
		year = episode.Published.Year()
	}

	return playback.Item{
		Source: SourceName, Ref: Ref(episode.ID), Title: episode.Title, Artist: podcast.Author,
		Album: podcast.Title, AlbumRef: Ref(podcast.ID), From: playback.Origin{Source: "", Ref: ""},
		Format: playback.Format{Codec: codec, BitDepth: 0, SampleRate: 0, Bitrate: 0},
		Gain:   playback.Gain{}, Year: year, Disc: 0, Number: 0, TrackCount: 0, Duration: episode.Duration,
	}
}

// ParseRef reads the ID in an episode's or a podcast's ref.
//
// Parameters:
//   - ref: the ref.
//
// Returns:
//   - int64: the ID.
//   - error: [ErrBadRef].
func ParseRef(ref string) (int64, error) {
	id, err := strconv.ParseInt(ref, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("%w: %q", ErrBadRef, ref)
	}

	return id, nil
}

// Ref returns the ref of an episode or a podcast: its ID in decimal.
//
// Parameters:
//   - id: the ID.
//
// Returns:
//   - string: the ref.
func Ref(id int64) string {
	return strconv.FormatInt(id, 10)
}
