// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"strings"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/sources/radio/browser"
)

// Taking a station from radio-browser.info.
const (
	// genreTags is how many of a station's first tags make its genre.
	genreTags = 2
	// genreJoin joins the tags of a genre, as in jazz / eclectic.
	genreJoin = " / "
)

// Listed returns the stream and the details to add a station radio-browser.info lists with:
// its name and stream, its genre from its first tags, its country, codec, bitrate and homepage,
// whether its bitrate varies, as an HLS or FLAC stream's does, and its UUID, so a play of it
// tells the directory. What gofi would refuse is left out, so the station still adds: a name is
// cut to fit, a country code that is not two letters, a codec gofi does not know and a homepage
// that is not a web address are left unknown.
//
// Parameters:
//   - found: the station, as the directory lists it.
//
// Returns:
//   - Entry: the station's name and stream URL, the resolved one when the directory has it.
//   - Details: what the directory says of the station.
func Listed(found *browser.Station) (Entry, Details) {
	codec := codecOf(found.Codec)

	details := Details{
		Genre: genreOf(found.Tags), Country: countryOf(found.CountryCode), Codec: codec, Homepage: "",
		UUID: found.UUID, Kbps: 0, Variable: found.HLS || codec == flacLabel(),
	}

	if webAddress(found.Homepage) {
		details.Homepage = found.Homepage
	}

	if found.Bitrate > 0 && found.Bitrate <= maxKbps {
		details.Kbps = found.Bitrate
	}

	return Entry{Name: cut(strings.TrimSpace(found.Name), maxName), URL: found.StreamURL()}, details
}

// genreOf makes a genre of a station's first tags, such as jazz / eclectic.
//
// Parameters:
//   - tags: the station's tags, most telling first.
//
// Returns:
//   - string: the genre, at most [maxName] characters, or "" for a station without tags.
func genreOf(tags []string) string {
	return cut(strings.Join(tags[:min(len(tags), genreTags)], genreJoin), maxName)
}

// countryOf returns a country code the stations take.
//
// Parameters:
//   - code: the code the directory gives.
//
// Returns:
//   - string: the code, or "" when it is not two letters.
func countryOf(code string) string {
	details, err := checkDetails(Details{
		Genre: "", Country: code, Codec: "", Homepage: "", UUID: "", Kbps: 0, Variable: false,
	})
	if err != nil {
		return ""
	}

	return details.Country
}

// codecOf labels a codec as the directory names it the way gofi labels the codec of a stream,
// as [audio.CodecLabel] does. AAC+ is HE-AAC, which gofi labels AAC, and a codec with video,
// such as AAC,H.264, is labeled by its audio.
//
// Parameters:
//   - codec: the codec, such as MP3, AAC+, OGG or UNKNOWN.
//
// Returns:
//   - string: the label, such as MP3, AAC or VORBIS, or "" for a codec neither gofi nor ffmpeg
//     is known to decode, which the stream's report fills.
func codecOf(codec string) string {
	audioCodec, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(codec)), ",")

	name := strings.TrimSuffix(strings.TrimSpace(audioCodec), "+")

	if name == "" || strings.ContainsAny(name, "./\\ ") {
		return ""
	}

	label := audio.CodecLabel("station." + name)
	if audio.DecoderFor(label, nil) == audio.DecoderUnknown {
		return ""
	}

	return label
}

// flacLabel returns the label of FLAC, whose bitrate follows the music.
//
// Returns:
//   - string: FLAC.
func flacLabel() string {
	return audio.CodecLabel("station.flac")
}
