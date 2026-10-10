// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"context"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
)

// Station is a fake internet radio station, such as SomaFM, that streams silent MP3 audio until
// the listener hangs up. It says what it is in its ICY headers, and what is on air in ICY
// metadata to a listener that asks for it.
type Station struct {
	// server is the HTTP server.
	server *httptest.Server
	// Name is the name the station gives itself.
	Name string
	// Genre is the station's genre.
	Genre string
	// Description is the station's description.
	Description string
	// Title is what the station says is on air.
	Title string
	// Kbps is the bitrate the station gives, in kilobits per second.
	Kbps int
}

// The fake station's stream: silent MPEG-1 Layer III frames at 128 kbps and 44.1 kHz in mono,
// with the metadata interval Icecast servers use.
const (
	// stationKbps is the frames' bitrate.
	stationKbps = 128
	// stationMetaint is how many bytes of audio come between two ICY metadata blocks.
	stationMetaint = 8192
	// frameSize is the size of one frame: 144 * 128,000 / 44,100 bytes, without padding.
	frameSize = 417
	// frameSync is the first byte of a frame header, which starts the sync word.
	frameSync = 0xFF
	// frameVersion ends the sync word and names MPEG-1 Layer III without CRC.
	frameVersion = 0xFB
	// frameRate names 128 kbps at 44.1 kHz without padding.
	frameRate = 0x90
	// frameMode names mono.
	frameMode = 0xC0
	// icyBlock is the unit of an ICY metadata block's length.
	icyBlock = 16
	// mpegType is the media type of the stream.
	mpegType = "audio/mpeg"
)

// NewStation starts a fake station that names itself Groove Salad, an ambient station, and says
// Bonobo - Kerala is on air. The caller closes it.
//
// Returns:
//   - *Station: the running station.
func NewStation() *Station {
	station := &Station{
		server: nil, Name: "Groove Salad", Genre: "Ambient", Description: "Ambient beats & grooves",
		Title: "Bonobo - Kerala", Kbps: stationKbps,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /stream", station.serve)

	station.server = httptest.NewServer(mux)

	return station
}

// AddStation adds station to the sandbox's stations as name, with gofi radio add.
//
// Parameters:
//   - ctx: bounds the command.
//   - sb: the sandbox.
//   - name: what the user calls the station.
//   - station: the fake station.
//
// Returns:
//   - error: the command failure.
func AddStation(ctx context.Context, sb *Sandbox, name string, station *Station) error {
	_, err := sb.Run(ctx, "", "radio", "add", name, station.URL())

	return err
}

// Close hangs up on every listener and stops the station.
func (s *Station) Close() {
	s.server.CloseClientConnections()
	s.server.Close()
}

// URL returns the station's stream address.
//
// Returns:
//   - string: the address, such as http://127.0.0.1:41234/stream.
func (s *Station) URL() string {
	return s.server.URL + "/stream"
}

// serve streams to one listener until it hangs up, with ICY metadata when it asks for it.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (s *Station) serve(resp http.ResponseWriter, req *http.Request) {
	header := resp.Header()

	header.Set("Content-Type", mpegType)
	header.Set("Icy-Name", s.Name)
	header.Set("Icy-Genre", s.Genre)
	header.Set("Icy-Description", s.Description)
	header.Set("Icy-Br", strconv.Itoa(s.Kbps))

	metaint := 0
	if req.Header.Get("Icy-Metadata") == "1" {
		metaint = stationMetaint
		header.Set("Icy-Metaint", strconv.Itoa(metaint))
	}

	resp.WriteHeader(http.StatusOK)

	play(req.Context(), resp, metaint, s.Title)
}

// play writes silent frames to w until a write fails or ctx ends. With a metadata interval, an
// ICY metadata block follows every metaint bytes of audio: the first names title, and the rest
// are empty, as a station sends them while the title stays the same.
//
// Parameters:
//   - ctx: ends the stream.
//   - listener: where the stream goes.
//   - metaint: the bytes of audio between two metadata blocks, or 0 for no metadata.
//   - title: what is on air.
func play(ctx context.Context, listener io.Writer, metaint int, title string) {
	frame := silentFrame()
	meta := icyMetadata(title)
	audio := 0

	for ctx.Err() == nil {
		for chunk := frame; len(chunk) > 0; {
			size := len(chunk)
			if metaint > 0 {
				size = min(size, metaint-audio)
			}

			_, err := listener.Write(chunk[:size])
			if err != nil {
				return
			}

			chunk, audio = chunk[size:], audio+size

			if metaint > 0 && audio == metaint {
				_, err = listener.Write(meta)
				if err != nil {
					return
				}

				meta, audio = []byte{0}, 0
			}
		}
	}
}

// silentFrame returns one MPEG-1 Layer III frame of silence: a header for 128 kbps at 44.1 kHz
// in mono without CRC or padding, then side information and main data of zeros, which decode to
// silence.
//
// Returns:
//   - []byte: the frame.
func silentFrame() []byte {
	frame := make([]byte, 0, frameSize)

	frame = append(frame, frameSync, frameVersion, frameRate, frameMode)

	return append(frame, make([]byte, frameSize-len(frame))...)
}

// icyMetadata returns the ICY metadata block that names what is on air: its length in 16-byte
// units, then the StreamTitle field padded with zeros to that length. A title longer than one
// length byte counts is cut.
//
// Parameters:
//   - title: what is on air.
//
// Returns:
//   - []byte: the block.
func icyMetadata(title string) []byte {
	text := "StreamTitle='" + title + "';"
	blocks := min((len(text)+icyBlock-1)/icyBlock, math.MaxUint8)
	size := 1 + blocks*icyBlock

	block := append([]byte{byte(blocks)}, text[:min(len(text), size-1)]...)

	return append(block, make([]byte, size-len(block))...)
}
