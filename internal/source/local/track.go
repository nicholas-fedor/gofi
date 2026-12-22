// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package local

import (
	"cmp"
	"path/filepath"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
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
	// FiledArtist is the artist the track's folder files its album under, such as the one for
	// compilations, or "" when the tags decide it.
	FiledArtist string
	// Genre is the genre tag.
	Genre string
	// Codec names the decoder that plays the file, such as "flac", or "ffmpeg" for the formats only
	// ffmpeg decodes.
	Codec string
	// StreamCodec names the codec the file's stream header declares, in upper case, such as ALAC,
	// or "" when the header was not recognized.
	StreamCodec string
	// SortNames are the sort tags, such as ARTISTSORT.
	SortNames catalog.SortNames
	// Gain is the ReplayGain data the tags give, with the values they do not give flagged.
	Gain audio.Gain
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
}

// What the index's codec column keeps beside the names of the codecs gofi decodes itself.
const (
	// IndexFFmpeg is a file ffmpeg decodes.
	IndexFFmpeg = "ffmpeg"
	// IndexUnknown is a file of a format gofi does not know.
	IndexUnknown = "unknown"
)

// albumRefSep separates the artist from the title in an album ref, the ASCII unit separator. It is
// a control character that tags do not contain.
const albumRefSep = "\x1f"

// AlbumRef returns the ref of the album the catalog groups the track under, which the catalog's
// album tracks and cover take. The ref joins the track's [Track.ArtistRef] with its album title.
//
// Returns:
//   - string: the ref, or "" for a track without an album title, which belongs to no album.
func (t *Track) AlbumRef() string {
	if t.Album == "" {
		return ""
	}

	return AlbumRef(t.ArtistRef(), t.Album)
}

// ArtistRef returns the ref of the artist the catalog files the track's album under.
//
// That is the album artist tag. Without one it is the artist the track's folder gives, or else the
// artist tag.
//
// Returns:
//   - string: the ref, or "" for a track with none of them.
func (t *Track) ArtistRef() string {
	return cmp.Or(t.AlbumArtist, t.FiledArtist, t.Artist)
}

// AsTrack returns the track that plays the track's file from its path, with all its metadata. That
// includes the refs of its artist and album, its genre, disc, and number, and its ReplayGain data.
//
// Returns:
//   - catalog.Track: the track, from the local files.
func (t *Track) AsTrack() catalog.Track {
	return catalog.Track{
		Source:    source.LocalKey,
		Ref:       t.Path,
		Title:     t.Title,
		Artist:    t.Artist,
		ArtistRef: t.ArtistRef(),
		Album:     t.Album,
		AlbumRef:  t.AlbumRef(),
		Genre:     t.Genre,
		Format:    t.Format(),
		Gain:      t.Gain,
		Year:      t.Year,
		Disc:      t.DiscNo,
		Number:    t.TrackNo,
		Duration:  t.Duration,
	}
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

// AlbumRef returns the ref of an album, which is its artist and its title joined by the ASCII unit
// separator.
//
// Parameters:
//   - artist: the artist the album is filed under.
//   - title: the album title.
//
// Returns:
//   - string: the ref.
func AlbumRef(artist, title string) string {
	return artist + albumRefSep + title
}

// SplitAlbumRef splits an album ref that [AlbumRef] joined back into its artist and its title.
//
// Parameters:
//   - ref: the album ref.
//
// Returns:
//   - artist: the artist the album is filed under, which may be empty.
//   - title: the album title.
//   - ok: false when the ref lacks a separator or a title, which every album's ref has.
//
//nolint:nonamedreturns // Same-type returns need names.
func SplitAlbumRef(ref string) (artist, title string, ok bool) {
	artist, title, ok = strings.Cut(ref, albumRefSep)
	if !ok || title == "" {
		return "", "", false
	}

	return artist, title, true
}

// codecName names an indexed track's codec for display, in upper case, when its stream header named
// none. A file that ffmpeg decodes, or whose codec is unknown, is named by its extension, such as
// M4A or OPUS, since its decoder's name says nothing about the file.
//
// Parameters:
//   - track: the indexed track.
//
// Returns:
//   - string: the name, or "" when the file has no extension.
func codecName(track *Track) string {
	switch track.Codec {
	case IndexFFmpeg, IndexUnknown:
		return strings.ToUpper(strings.TrimPrefix(filepath.Ext(track.Path), "."))
	default:
		return strings.ToUpper(track.Codec)
	}
}
