// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"cmp"
	"errors"
	"net/url"
	"slices"
	"strings"
)

// Master is a master playlist, with the variants of one stream and the audio renditions they share.
type Master struct {
	// variants are the variant streams, in playlist order.
	variants []variant
	// audio are the audio renditions of the EXT-X-MEDIA tags, in playlist order.
	audio []rendition
}

// variant is one variant stream of a master playlist.
type variant struct {
	// uri is the address of the variant's media playlist.
	uri *url.URL
	// audio is the GROUP-ID of the audio renditions the variant plays with, or "".
	audio string
	// codecs are the variant's codecs, such as mp4a.40.2, or none when the playlist does not say.
	codecs []string
	// bandwidth is the variant's peak bitrate in bits per second, or 0 when unknown.
	bandwidth int64
}

// rendition is an audio rendition of a master playlist's EXT-X-MEDIA tag.
type rendition struct {
	// uri is the address of the rendition's media playlist, or nil for one carried inside the
	// variant streams.
	uri *url.URL
	// group is the rendition's GROUP-ID.
	group string
	// isDefault reports whether the playlist marks the rendition as the default of its group.
	isDefault bool
}

// Choice is the media playlist a master playlist's variants lead to.
type Choice struct {
	// URI is the address of the media playlist.
	URI *url.URL
	// Codecs are the codecs of the variant chosen, or none when unknown.
	Codecs []string
	// Bandwidth is the variant's peak bitrate in bits per second, or 0 when unknown.
	Bandwidth int64
}

// Variant classes, from the one chosen last to the one chosen first.
const (
	// classVideo is a variant with video as well as audio.
	classVideo = iota
	// classUnknown is a variant whose codecs the playlist does not give.
	classUnknown
	// classAudio is a variant with audio only.
	classAudio
)

// ErrNoAudio is returned for a master playlist that offers no stream gofi can play.
var ErrNoAudio = errors.New("the playlist offers no audio gofi plays")

// audioCodecs are the prefixes of the audio codecs, in lower case.
var audioCodecs = []string{"mp4a", "ac-3", "ec-3", "opus", "flac", "alac", "mp3"}

// Choose picks the variant to play.
//
// An audio-only variant is picked over one whose codecs are unknown, and that over one with video.
// Among audio-only variants and among unknown ones, it picks the highest bandwidth, for the best
// sound. Among variants with video, it picks the lowest, since only their audio plays.
//
// A variant with video whose audio group has a rendition of its own plays that rendition, which has
// audio alone.
//
// Returns:
//   - [Choice]: the media playlist to play.
//   - error: [ErrNoAudio] when the playlist lists no variants.
func (m *Master) Choose() (Choice, error) {
	if len(m.variants) == 0 {
		return Choice{URI: nil, Codecs: nil, Bandwidth: 0}, ErrNoAudio
	}

	best := slices.MaxFunc(m.variants, func(first, second variant) int {
		if classFirst, classSecond := classOf(first.codecs), classOf(second.codecs); classFirst != classSecond {
			return classFirst - classSecond
		}

		if classOf(first.codecs) == classVideo {
			return cmp.Compare(second.bandwidth, first.bandwidth)
		}

		return cmp.Compare(first.bandwidth, second.bandwidth)
	})

	picked := Choice{URI: best.uri, Codecs: best.codecs, Bandwidth: best.bandwidth}

	if classOf(best.codecs) != classAudio {
		if own := m.rendition(best.audio); own != nil {
			picked.URI, picked.Codecs = own, AudioOnly(best.codecs)
		}
	}

	return picked, nil
}

// rendition returns the address of the audio rendition of group that has a playlist of its own.
// That is the group's default, or else its first.
//
// Parameters:
//   - group: the GROUP-ID, or "" for none.
//
// Returns:
//   - *[url.URL]: the rendition's media playlist, or nil when the group has none of its own.
func (m *Master) rendition(group string) *url.URL {
	var found *url.URL

	for _, entry := range m.audio {
		if group == "" || entry.group != group || entry.uri == nil {
			continue
		}

		if entry.isDefault {
			return entry.uri
		}

		if found == nil {
			found = entry.uri
		}
	}

	return found
}

// parseMaster parses the lines of a master playlist after its header.
//
// Parameters:
//   - base: the playlist's address, which its URIs resolve against.
//   - lines: the lines after #EXTM3U.
//
// Returns:
//   - *[Master]: the playlist.
//   - error: [ErrBadPlaylist] for a URI that does not resolve or a variant without one.
func parseMaster(base *url.URL, lines []string) (*Master, error) {
	parsed := &Master{variants: nil, audio: nil}

	var pending *variant

	for _, line := range lines {
		name, value := splitTag(line)

		switch {
		case name == streamTag:
			attrs := ParseAttributes(value)

			pending = &variant{
				uri: nil, audio: attrs["AUDIO"], codecs: splitCodecs(attrs["CODECS"]),
				bandwidth: attrs.integer("BANDWIDTH"),
			}
		case name == "#EXT-X-MEDIA":
			entry, ok, err := parseRendition(base, value)
			if err != nil {
				return nil, err
			}

			if ok {
				parsed.audio = append(parsed.audio, entry)
			}
		case strings.HasPrefix(line, "#") || pending == nil:
			// Other tags, comments, and a URI that no variant names are not needed.
		default:
			uri, err := resolve(base, line)
			if err != nil {
				return nil, err
			}

			pending.uri = uri
			parsed.variants = append(parsed.variants, *pending)
			pending = nil
		}
	}

	return parsed, nil
}

// parseRendition parses an EXT-X-MEDIA tag.
//
// Parameters:
//   - base: the playlist's address.
//   - value: the tag's attribute list.
//
// Returns:
//   - rendition: the rendition.
//   - bool: false for a rendition that is not audio.
//   - error: [ErrBadPlaylist] for a URI that does not resolve.
func parseRendition(base *url.URL, value string) (rendition, bool, error) {
	attrs := ParseAttributes(value)
	if attrs["TYPE"] != "AUDIO" {
		return rendition{uri: nil, group: "", isDefault: false}, false, nil
	}

	entry := rendition{uri: nil, group: attrs["GROUP-ID"], isDefault: attrs["DEFAULT"] == "YES"}

	if ref, ok := attrs["URI"]; ok {
		uri, err := resolve(base, ref)
		if err != nil {
			return rendition{uri: nil, group: "", isDefault: false}, false, err
		}

		entry.uri = uri
	}

	return entry, true, nil
}

// classOf returns a variant's class by its codecs.
//
// Parameters:
//   - codecs: the variant's codecs.
//
// Returns:
//   - int: the variant's class. A variant of audio only ranks highest, then one whose codecs the
//     playlist does not give, and one with video as well as audio lowest.
func classOf(codecs []string) int {
	if len(codecs) == 0 {
		return classUnknown
	}

	if len(AudioOnly(codecs)) == len(codecs) {
		return classAudio
	}

	return classVideo
}

// AudioOnly returns the audio codecs of a list of codecs.
//
// Parameters:
//   - codecs: the codecs.
//
// Returns:
//   - []string: the audio codecs, in order.
func AudioOnly(codecs []string) []string {
	var kept []string

	for _, codec := range codecs {
		if isAudio(codec) {
			kept = append(kept, codec)
		}
	}

	return kept
}

// isAudio reports whether a codec is an audio codec.
//
// Parameters:
//   - codec: the codec, such as mp4a.40.2 or avc1.64001f.
//
// Returns:
//   - bool: whether it is an audio codec.
func isAudio(codec string) bool {
	codec = strings.ToLower(codec)

	return slices.ContainsFunc(audioCodecs, func(prefix string) bool { return strings.HasPrefix(codec, prefix) })
}

// splitCodecs splits a CODECS attribute into its codecs.
//
// Parameters:
//   - value: the attribute's value, such as mp4a.40.2,avc1.64001f.
//
// Returns:
//   - []string: the codecs, or none for an empty value.
func splitCodecs(value string) []string {
	var codecs []string

	for codec := range strings.SplitSeq(value, ",") {
		if codec = strings.TrimSpace(codec); codec != "" {
			codecs = append(codecs, codec)
		}
	}

	return codecs
}
