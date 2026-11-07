// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

// Format describes how a track's file is encoded as its source reports it, for display. A
// source may transcode the file for playback, so the audio heard can differ. Each field is its
// zero value when unknown.
type Format struct {
	// Codec names the codec in upper case, such as FLAC or MP3. When the source names no codec,
	// it names the file format, such as M4A.
	Codec string
	// BitDepth is the number of bits per sample, such as 16.
	BitDepth int
	// SampleRate is the number of samples per second, such as 44100.
	SampleRate int
	// Bitrate is the number of kilobits per second, such as 320. For a variable bitrate it is
	// the average or nominal rate the source gives.
	Bitrate int
}
