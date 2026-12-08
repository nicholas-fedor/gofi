// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
	"bytes"
	"encoding/binary"
	"net/http"
	"slices"
	"strconv"
	"time"
)

// fakeMedia is one encoding of a generated track.
type fakeMedia struct {
	// AudioCodec is the encoding's codec.
	AudioCodec string `json:"audioCodec"`
	// Part holds the file.
	Part []fakePart `json:"Part"` //nolint:tagliatelle // The Plex wire format capitalizes it.
	// Bitrate is the encoding's bitrate in kbps, which listings include too.
	Bitrate int `json:"bitrate"`
}

// fakePart is the file of a generated track.
type fakePart struct {
	// Key streams the file.
	Key string `json:"key"`
	// Container is the format.
	Container string `json:"container"`
	// Stream lists the file's streams, which only an item's own metadata includes.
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
	// ID identifies a lyrics stream, or is 0 for an audio stream, which the server lists without
	// one here.
	ID int `json:"id,omitempty"`
}

// Parts that tests read by byte ranges, which the server lists for no track.
const (
	// DroppingPart is a part whose connection drops a third of the way through when asked for
	// the whole file, as a server or network that ends a long stream does. Asked for a byte
	// range, it sends that range. [DroppingFile] is its file.
	DroppingPart = "/library/parts/10/1/file.flac"
	// WAVPart is a part of a WAV file with 5,000 frames of 8-bit mono audio at 1 kHz.
	WAVPart = "/library/parts/8/1/file.wav"
	// OggPart is a part of a file that starts as Ogg does, followed by 5,000 zero bytes.
	OggPart = "/library/parts/9/1/file.ogg"
	// rangedFrames is how many frames the WAV file holds, and how many zero bytes follow the Ogg
	// file's start.
	rangedFrames = 5000
	// droppingSize is the size of the dropping part's file.
	droppingSize = 30000
	// droppingCycle is the count the dropping part's bytes go up to before they start again at 0.
	droppingCycle = 251
)

// The WAV file's format, as its header states it.
const (
	// wavHeaderRest is the size of the header after the RIFF size field.
	wavHeaderRest = 36
	// wavFormatSize is the size of the fmt chunk's body.
	wavFormatSize = 16
	// wavPCM is the format code of integer PCM.
	wavPCM = 1
	// wavChannels is the channel count, which is also the bytes of one frame at 8 bits.
	wavChannels = 1
	// wavRate is the sample rate in Hz.
	wavRate = 1000
	// wavBits is the bits of each sample.
	wavBits = 8
)

// The audio stream of every generated track is a 16-bit FLAC at 44.1 kHz and 1,011 kbps. Its
// loudness analysis gives an album gain of -6.50 dB at a peak of 1. It gives a track gain at a
// peak of 0.98 that is -7.10 dB for an album's first track, -8.10 dB for its second, and so on.
// This gives each track details of its own.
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

// fileMedia returns the encoding of a generated track, with its codec, its bitrate and its file.
// It leaves out the file's streams, as listings do.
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
				ID: 0,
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

// DroppingFile returns the file of [DroppingPart]: 30,000 bytes that count up modulo 251, so a
// part out of place shows.
//
// Returns:
//   - []byte: the file.
func DroppingFile() []byte {
	file := make([]byte, 0, droppingSize)
	for i := range droppingSize {
		file = append(file, byte(i%droppingCycle))
	}

	return file
}

// Ranges returns the Range header of each request so far for [DroppingPart] by byte ranges, and
// of every request for [WAVPart] and [OggPart].
//
// Returns:
//   - []string: the headers, in order.
func (f *Fake) Ranges() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.ranges)
}

// servePart answers a request for a file. [DroppingPart], [WAVPart] and [OggPart] serve byte
// ranges, and record the request's Range header. The dropping part records a request only when
// it asks for a byte range. Every other part serves the start of a FLAC file. The caller
// holds mu.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Fake) servePart(resp http.ResponseWriter, req *http.Request) {
	var file []byte

	switch req.URL.Path {
	case DroppingPart:
		if req.Header.Get("Range") == "" {
			serveDropped(resp)

			return
		}

		resp.Header().Set("Content-Type", "audio/flac")

		file = DroppingFile()
	case WAVPart:
		resp.Header().Set("Content-Type", "application/octet-stream")

		file = wavFile()
	case OggPart:
		resp.Header().Set("Content-Type", "application/octet-stream")

		file = slices.Concat([]byte("OggS"), make([]byte, rangedFrames))
	default:
		resp.Header().Set("Content-Type", "audio/flac")
		reply(resp, "fLaC")

		return
	}

	f.ranges = append(f.ranges, req.Header.Get("Range"))

	http.ServeContent(resp, req, "", time.Time{}, bytes.NewReader(file))
}

// serveDropped sends a third of [DroppingFile] under the whole file's length, then drops the
// connection.
//
// Parameters:
//   - resp: the response.
func serveDropped(resp http.ResponseWriter) {
	file := DroppingFile()

	flusher, flushes := resp.(http.Flusher)
	hijacker, hijacks := resp.(http.Hijacker)

	if !flushes || !hijacks {
		http.Error(resp, "the test server neither flushes nor hands over connections", http.StatusInternalServerError)

		return
	}

	resp.Header().Set("Content-Type", "audio/flac")
	resp.Header().Set("Content-Length", strconv.Itoa(len(file)))
	resp.WriteHeader(http.StatusOK)
	reply(resp, string(file[:len(file)/3]))
	flusher.Flush()

	conn, _, err := hijacker.Hijack()
	if err == nil {
		_ = conn.Close()
	}
}

// wavFile returns the file of [WAVPart], a WAV file of 8-bit mono audio at 1 kHz whose frames
// are all silence.
//
// Returns:
//   - []byte: the file.
func wavFile() []byte {
	order := binary.LittleEndian

	file := []byte("RIFF")

	file = order.AppendUint32(file, wavHeaderRest+rangedFrames)
	file = append(file, "WAVEfmt "...)
	file = order.AppendUint32(file, wavFormatSize)
	file = order.AppendUint16(file, wavPCM)
	file = order.AppendUint16(file, wavChannels)
	file = order.AppendUint32(file, wavRate)
	file = order.AppendUint32(file, wavRate*wavChannels)
	file = order.AppendUint16(file, wavChannels)
	file = order.AppendUint16(file, wavBits)
	file = append(file, "data"...)
	file = order.AppendUint32(file, rangedFrames)

	return append(file, make([]byte, rangedFrames)...)
}
