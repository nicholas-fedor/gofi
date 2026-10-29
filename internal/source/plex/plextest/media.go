// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
	"strconv"
)

// fakeMedia is one encoding of a generated track.
type fakeMedia struct {
	// AudioCodec is the encoding's codec.
	AudioCodec string `json:"audioCodec"`
	// Part holds the file.
	Part []fakePart `json:"Part"` //nolint:tagliatelle // The Plex wire format capitalizes it.
	// Bitrate is the encoding's bitrate in kbps, which listings carry too.
	Bitrate int `json:"bitrate"`
}

// fakePart is the file of a generated track.
type fakePart struct {
	// Key streams the file.
	Key string `json:"key"`
	// Container is the format.
	Container string `json:"container"`
	// Stream lists the file's streams, which only an item's own metadata carries.
	Stream []fakeStream `json:"Stream,omitempty"` //nolint:tagliatelle // The Plex wire format capitalizes it.
	// Size is the file size.
	Size int `json:"size"`
}

// fakeStream is one stream of a generated track's file.
type fakeStream struct {
	// Codec is the stream's codec.
	Codec string `json:"codec"`
	// Gain is the track gain in dB, as text, the way the server's analysis sends its values.
	Gain string `json:"gain"`
	// AlbumGain is the album gain in dB, as text.
	AlbumGain string `json:"albumGain"`
	// Peak is the track peak, as text.
	Peak string `json:"peak"`
	// AlbumPeak is the album peak, as text.
	AlbumPeak string `json:"albumPeak"`
	// StreamType is the kind of stream, 2 for audio.
	StreamType int `json:"streamType"`
	// BitDepth is the number of bits per sample.
	BitDepth int `json:"bitDepth"`
	// SamplingRate is the number of samples per second.
	SamplingRate int `json:"samplingRate"`
}

// The audio stream of every generated track is a 16-bit FLAC at 44.1 kHz and 1,011 kbps. Its
// loudness analysis gives an album gain of -6.50 dB at a peak of 1. It gives a track gain at a
// peak of 0.98 that is -7.10 dB for an album's first track, -8.10 dB for its second, and so on.
// So each track's details are its own.
const (
	// streamCodec is the stream's codec.
	streamCodec = "flac"
	// streamAudio is the stream type of audio.
	streamAudio = 2
	// streamBitDepth is the stream's bit depth.
	streamBitDepth = 16
	// streamSamplingRate is the stream's sample rate.
	streamSamplingRate = 44100
	// mediaBitrate is the encoding's bitrate in kbps.
	mediaBitrate = 1011
	// streamGainBase plus a track's number is the whole part of its gain, in dB below zero.
	streamGainBase = 6
	// streamGainFraction ends the text of every track gain.
	streamGainFraction = ".10"
	// streamAlbumGain is the album gain, as the server's text.
	streamAlbumGain = "-6.50"
	// streamPeak is the track peak, as the server's text.
	streamPeak = "0.98"
	// streamAlbumPeak is the album peak, as the server's text.
	streamAlbumPeak = "1"
)

// fileMedia returns the encoding of a generated track, which names its codec and bitrate and
// holds its file. It leaves out the file's streams, as listings do.
//
// Parameters:
//   - id: the track's ID.
//
// Returns:
//   - []fakeMedia: the encoding.
func fileMedia(id string) []fakeMedia {
	return []fakeMedia{{AudioCodec: streamCodec, Part: []fakePart{filePart(id)}, Bitrate: mediaBitrate}}
}

// filePart returns the file of a generated track, without its streams.
//
// Parameters:
//   - id: the track's ID.
//
// Returns:
//   - fakePart: the file, which streams from a part key made from id.
func filePart(id string) fakePart {
	return fakePart{Key: "/library/parts/" + id + "/1/file.flac", Container: "flac", Stream: nil, Size: trackSize}
}

// withStreams returns a copy of a track's encodings with the audio stream on each file, as the
// server lists an item's own metadata.
//
// Parameters:
//   - media: the encodings.
//   - number: the track's number on its album, which sets its gain.
//
// Returns:
//   - []fakeMedia: the copy, or nil for a track without encodings.
func withStreams(media []fakeMedia, number int) []fakeMedia {
	if media == nil {
		return nil
	}

	streamed := make([]fakeMedia, 0, len(media))

	for _, encoding := range media {
		parts := make([]fakePart, 0, len(encoding.Part))

		for _, part := range encoding.Part {
			part.Stream = []fakeStream{{
				Codec: streamCodec, StreamType: streamAudio, BitDepth: streamBitDepth, SamplingRate: streamSamplingRate,
				Gain: trackGain(number), AlbumGain: streamAlbumGain, Peak: streamPeak, AlbumPeak: streamAlbumPeak,
			}}
			parts = append(parts, part)
		}

		streamed = append(streamed, fakeMedia{AudioCodec: encoding.AudioCodec, Part: parts, Bitrate: encoding.Bitrate})
	}

	return streamed
}

// trackGain returns the track gain of a track, as the server's text.
//
// Parameters:
//   - number: the track's number on its album.
//
// Returns:
//   - string: the gain in dB, -7.10 for the first track, -8.10 for the second, and so on.
func trackGain(number int) string {
	return "-" + strconv.Itoa(streamGainBase+number) + streamGainFraction
}
