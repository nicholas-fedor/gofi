// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/e2e/fixture"
)

// Transcodes from a time offset.
const (
	// transcodeFormat is the format a stream call asks for to transcode from a time offset.
	transcodeFormat = "mp3"
)

// ServeFLAC makes every song a FLAC file without a seek table, which a seek cannot open by byte
// ranges. A seek then asks for a transcode from its time offset. Call it before gofi asks for a
// song.
func (s *Subsonic) ServeFLAC() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.flac = true
}

// Transcodes returns the time offsets of the stream calls that asked for a transcode from one.
//
// Returns:
//   - []int: the offsets in seconds, in order.
func (s *Subsonic) Transcodes() []int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.transcodes)
}

// songFile returns what a stream call for one song sends. A call that asks for MP3 from a time
// offset gets silent MP3 frames from there to the song's end, as a server that starts
// transcodes partway through sends them. Any other call gets the song's file, FLAC or WAV.
//
// Parameters:
//   - index: the album index.
//   - track: the track's index in the album.
//   - query: the stream call's query.
//
// Returns:
//   - []byte: the body.
//   - string: its media type.
func (s *Subsonic) songFile(index, track int, query url.Values) ([]byte, string) {
	length := s.albums[index].Tracks[track].Length

	offset, err := strconv.Atoi(query.Get("timeOffset"))
	if err == nil && query.Get("format") == transcodeFormat {
		s.mu.Lock()

		s.transcodes = append(s.transcodes, offset)
		s.mu.Unlock()

		return fixture.Silence(max(length-time.Duration(offset)*time.Second, 0)), fixture.MPEGType
	}

	if s.servesFLAC() {
		return fixture.FLACFile(length), fixture.FLACType
	}

	return fixture.WAVFile(&s.albums[index], track), wavType
}

// servesFLAC reports whether every song is a FLAC file.
//
// Returns:
//   - bool: whether it is.
func (s *Subsonic) servesFLAC() bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.flac
}
