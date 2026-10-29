// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package header

import (
	"encoding/binary"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// oggPage returns a first Ogg page of the given stream structure version holding packet.
func oggPage(version byte, packet []byte) []byte {
	page := append([]byte(oggMagic), version, 0x02)
	page = append(page, make([]byte, oggSegmentsAt-len(page))...)

	var table []byte

	rest := len(packet)
	for ; rest >= oggLastLacing; rest -= oggLastLacing {
		table = append(table, oggLastLacing)
	}

	table = append(table, byte(rest))
	page = append(page, byte(len(table)))
	page = append(page, table...)

	return append(page, packet...)
}

// vorbisPacket returns a Vorbis identification header with version and rate.
func vorbisPacket(version, rate uint32) []byte {
	packet := binary.LittleEndian.AppendUint32([]byte(vorbisMagic), version)
	packet = append(packet, 2)
	packet = binary.LittleEndian.AppendUint32(packet, rate)

	return append(packet, make([]byte, 14)...)
}

// opusPacket returns an Opus identification header with version and input rate.
func opusPacket(version byte, input uint32) []byte {
	packet := append([]byte(opusMagic), version, 2, 0x38, 0x01)
	packet = binary.LittleEndian.AppendUint32(packet, input)

	return append(packet, 0, 0, 0)
}

// TestOgg covers reading the identification header of the first Ogg page:
//   - Vorbis.
//   - Opus encoded from 44.1 kHz audio.
//   - Opus without an input rate.
//   - an Opus input rate no audio has.
//   - a first packet longer than one segment.
func TestOgg(t *testing.T) {
	t.Parallel()

	long := append(vorbisPacket(0, 32_000), make([]byte, 300)...)

	// tests lists each first packet and the format it declares.
	tests := []struct {
		// name names the case.
		name string
		// packet is the first packet.
		packet []byte
		// want is the format.
		want Info
	}{
		{name: "vorbis", packet: vorbisPacket(0, 44_100), want: Info{Codec: "VORBIS", SampleRate: 44_100}},
		{
			name: "opus", packet: opusPacket(1, 44_100),
			want: Info{Codec: "OPUS", SampleRate: 48_000, InputRate: 44_100},
		},
		{name: "opus without input rate", packet: opusPacket(1, 0), want: Info{Codec: "OPUS", SampleRate: 48_000}},
		{
			name: "opus implausible input rate", packet: opusPacket(1, 0xffffffff),
			want: Info{Codec: "OPUS", SampleRate: 48_000},
		},
		{name: "long packet", packet: long, want: Info{Codec: "VORBIS", SampleRate: 32_000}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			info, err := probeBytes(t, oggPage(0, tt.packet))
			require.NoError(t, err)
			assert.Equal(t, tt.want, info)
		})
	}
}

// TestOggUnrecognized covers Ogg streams the probe cannot read:
//   - a page version other than 0.
//   - a codec other than Vorbis or Opus.
//   - a Vorbis header with a version other than 0 or no sample rate.
//   - a short Vorbis or Opus header.
//   - an Opus major version other than 0.
//   - a page cut off inside its segment table.
func TestOggUnrecognized(t *testing.T) {
	t.Parallel()

	page := oggPage(0, vorbisPacket(0, 44_100))

	// tests maps each case to its file.
	tests := map[string][]byte{
		"page version":   oggPage(1, vorbisPacket(0, 44_100)),
		"speex":          oggPage(0, []byte("Speex   1.2\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00")),
		"vorbis version": oggPage(0, vorbisPacket(1, 44_100)),
		"vorbis rate":    oggPage(0, vorbisPacket(0, 0)),
		"short vorbis":   oggPage(0, vorbisPacket(0, 44_100)[:12]),
		"short opus":     oggPage(0, opusPacket(1, 48_000)[:16]),
		"opus version":   oggPage(0, opusPacket(0x10, 48_000)),
		"cut off":        page[:oggPageHeaderSize],
	}

	for name, file := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := probeBytes(t, file)
			require.ErrorIs(t, err, ErrUnrecognized)
		})
	}
}
