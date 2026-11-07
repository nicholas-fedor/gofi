// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package local

import (
	"cmp"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// Track is an indexed local file.
type Track struct {
	// ModTime is when the file last changed.
	ModTime time.Time
	// Path is the file's path, which identifies the track.
	Path string
	// Root is the library folder the file was found under.
	Root string
	// Title is the title tag, or the file name without its extension.
	Title string
	// Artist is the track artist tag.
	Artist string
	// Album is the album title tag.
	Album string
	// AlbumArtist is the album artist tag.
	AlbumArtist string
	// Genre is the genre tag.
	Genre string
	// Codec names the decoder that plays the file, such as flac, or ffmpeg for the formats only
	// ffmpeg decodes.
	Codec string
	// StreamCodec names the codec the file's stream header declares, in upper case, such as ALAC,
	// or "" when the header was not recognized.
	StreamCodec string
	// ID is the index's row ID.
	ID int64
	// Size is the file's size in bytes.
	Size int64
	// Duration is the track's length.
	Duration time.Duration
	// TrackNo is the track number tag, or 0.
	TrackNo int
	// DiscNo is the disc number tag, or 0.
	DiscNo int
	// Year is the release year tag, or 0.
	Year int
	// BitDepth is the number of bits per sample the header declares, or 0 when it gives none.
	BitDepth int
	// SampleRate is the number of samples per second the header declares, or 0 when unknown.
	SampleRate int
	// Gain is the ReplayGain data the tags give, with the values they do not give flagged.
	Gain audio.Gain
}

// What the index's codec column keeps beside the names of the codecs gofi decodes itself.
const (
	// IndexFFmpeg is a file ffmpeg decodes.
	IndexFFmpeg = "ffmpeg"
	// IndexUnknown is a file of a format gofi does not know.
	IndexUnknown = "unknown"
)

// AlbumRef returns the ref of the album the catalog groups the track under, which
// [Catalog.AlbumTracks] and [Catalog.Art] take. The ref joins its album artist, or its artist
// when that tag is empty, with its album title.
//
// Returns:
//   - string: the ref, or "" for a track without an album title, which belongs to no album.
func (t *Track) AlbumRef() string {
	if t.Album == "" {
		return ""
	}

	return albumRef(cmp.Or(t.AlbumArtist, t.Artist), t.Album)
}

// Format returns how the track's file is encoded, for display. The codec is the one its stream
// header declares, or a name from its decoder or extension when the header was not recognized.
//
// Returns:
//   - audio.Format: the format, with the bit depth and sample rate at 0 when unknown.
func (t *Track) Format() audio.Format {
	codec := t.StreamCodec
	if codec == "" {
		codec = codecName(t)
	}

	return audio.Format{Codec: codec, BitDepth: t.BitDepth, SampleRate: t.SampleRate, Bitrate: 0}
}

// Item returns the queue item that plays the track's file from its path, with the track's
// display metadata, the ref of its album and its ReplayGain data.
//
// Returns:
//   - queue.Item: the item.
func (t *Track) Item() queue.Item {
	item := Item(t.Path)

	item.Title = t.Title
	item.Artist = t.Artist
	item.Album = t.Album
	item.AlbumRef = t.AlbumRef()
	item.Year = t.Year
	item.Duration = t.Duration
	item.Format = t.Format()
	item.Gain = t.Gain

	return item
}
