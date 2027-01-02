// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/audio/id3"

	"github.com/nicholas-fedor/flac-decoder/metadata"
)

// The ID3v2 frames that are not a text alone.
const (
	// userTextFrame holds a text with a name, such as a loudness tag.
	userTextFrame = "TXXX"
	// lyricsFrame holds lyrics.
	lyricsFrame = "USLT"
	// genreFrame holds a genre as a name or a number.
	genreFrame = "TCON"
	// pictureFrame holds a picture.
	pictureFrame = "APIC"
)

// frameFields gives the field of each ID3v2 frame. ID3v2.4 puts the date in TDRC, and the versions
// before it have the year in TYER.
var frameFields = map[string]string{
	"TIT2": fieldTitle, "TPE1": fieldArtist, "TALB": fieldAlbum, "TPE2": fieldAlbumArtist, genreFrame: fieldGenre,
	lyricsFrame: fieldLyrics, "TRCK": fieldTrack, "TPOS": fieldDisc, "TDRC": fieldDate, "TYER": fieldYear,
	"TSOT": fieldTitleSort, "TSOP": fieldArtistSort, "TSOA": fieldAlbumSort, "TSO2": fieldAlbumArtistSort,
}

// id3Fields reads the ID3v2 tag at the start of a file. Of frames with the same meaning, the first one
// counts.
//
// Parameters:
//   - src: the file, at its start.
//   - found: takes the tags.
func id3Fields(src *watchedFile, found fields) {
	limit := func(id string) int64 {
		name, ok := frameFields[id]
		if id == userTextFrame || ok && found[name] == "" {
			return maxText
		}

		return 0
	}

	for frame, err := range id3.Frames(src, limit) {
		if err != nil {
			return
		}

		switch frame.ID {
		case userTextFrame:
			name, text := frame.UserText()
			found.addGain(name, text)
		case lyricsFrame:
			found.add(fieldLyrics, frame.Lyrics())
		case genreFrame:
			found.add(fieldGenre, id3.Genre(frame.Text()))
		default:
			found.add(frameFields[frame.ID], frame.Text())
		}
	}
}

// id3Cover reads the pictures of the ID3v2 tag at the start of a file, up to the front cover.
//
// Parameters:
//   - src: the file, at its start.
//   - choice: takes the pictures.
func id3Cover(src *watchedFile, choice *coverChoice) {
	limit := func(id string) int64 {
		if id == pictureFrame {
			return maxCover
		}

		return 0
	}

	for frame, err := range id3.Frames(src, limit) {
		if err != nil {
			return
		}

		picture, ok := frame.Picture()
		if !ok {
			continue
		}

		choice.add(metadata.PictureType(picture.Type), Picture{
			MediaType: strings.ToLower(picture.MediaType), Data: picture.Data,
		})

		if choice.front {
			return
		}
	}
}

// id3v1Fields reads the ID3v1 tag at the end of a file, if there is one.
//
// Parameters:
//   - src: the file.
//   - found: takes the tags.
func id3v1Fields(src *watchedFile, found fields) {
	size := src.size()
	if size < id3.V1Size {
		return
	}

	tag, ok := id3.ParseV1(src.readAt(size-id3.V1Size, make([]byte, id3.V1Size)))
	if !ok {
		return
	}

	found.add(fieldTitle, tag.Title)
	found.add(fieldArtist, tag.Artist)
	found.add(fieldAlbum, tag.Album)
	found.add(fieldYear, tag.Year)
	found.add(fieldGenre, tag.Genre)
	found.add(fieldTrack, strconv.Itoa(tag.Track))
}
