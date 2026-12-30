// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package header

import (
	"encoding/binary"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/mp4/mp4test"
)

// sampleEntry returns the fields of an audio sample entry with a sound description version, a
// sample size, and a 16-bit sample rate, followed by extra fields of a size in bytes.
//
// Parameters:
//   - version: the sound description version.
//   - bits: the sample size in bits.
//   - rate: the sample rate in Hz.
//   - extra: how many bytes follow the fields.
//
// Returns:
//   - []byte: the fields.
func sampleEntry(version, bits uint16, rate uint32, extra int) []byte {
	fields := make([]byte, entrySize+extra)
	binary.BigEndian.PutUint16(fields[6:], 1)
	binary.BigEndian.PutUint16(fields[entryVersionAt:], version)
	binary.BigEndian.PutUint16(fields[16:], 2)
	binary.BigEndian.PutUint16(fields[18:], bits)
	binary.BigEndian.PutUint32(fields[entryRateAt:], rate<<fixedPointShift)

	return fields
}

// alacConfig returns an ALAC configuration box.
//
// Parameters:
//   - bits: the sample size in bits.
//   - rate: the sample rate in Hz.
//
// Returns:
//   - []byte: the box.
func alacConfig(bits byte, rate uint32) []byte {
	body := make([]byte, alacConfigSize)
	binary.BigEndian.PutUint32(body[4:], 4096)
	body[alacDepthAt] = bits
	binary.BigEndian.PutUint32(body[alacRateAt:], rate)

	return mp4test.Box(alacType, body)
}

// track returns a track box whose sample description holds entry.
//
// Parameters:
//   - entry: the sample entry.
//
// Returns:
//   - []byte: the track box.
func track(entry []byte) []byte {
	stsd := mp4test.Box("stsd", []byte{0, 0, 0, 0, 0, 0, 0, 1}, entry)

	return mp4test.Box("trak", mp4test.Box("tkhd", make([]byte, 84)),
		mp4test.Box("mdia", mp4test.Box("mdhd", make([]byte, 24)), mp4test.Box("minf", mp4test.Box("stbl", stsd))))
}

// m4a returns an MP4 file whose audio data comes before its movie box of tracks.
//
// Parameters:
//   - tracks: the track boxes.
//
// Returns:
//   - []byte: the file.
func m4a(tracks ...[]byte) []byte {
	ftyp := mp4test.Box("ftyp", []byte("M4A \x00\x00\x02\x00M4A isom"))
	moov := mp4test.Box("moov", append([][]byte{mp4test.Box("mvhd", make([]byte, 100))}, tracks...)...)

	return slices.Concat(ftyp, mp4test.Box("free"), mp4test.LargeBox("mdat", make([]byte, 6000)), moov)
}

// TestMP4 covers finding the audio track of an MP4 file:
//   - ALAC with its configuration box in version 0, 1, and 2 sound descriptions.
//   - ALAC without a configuration box.
//   - AAC.
//   - AAC in a version 2 description, which moves the sample rate.
//   - an audio track after a cover art track.
func TestMP4(t *testing.T) {
	t.Parallel()

	alac := func(version uint16, extra int, config []byte) []byte {
		return track(mp4test.Box(alacType, sampleEntry(version, 24, 48_000, extra), config))
	}

	// tests lists each file and the format it declares.
	tests := []struct {
		// name names the case.
		name string
		// file is the MP4 file's bytes.
		file []byte
		// want is the format.
		want Info
	}{
		{
			name: "alac", file: m4a(alac(0, 0, alacConfig(24, 192_000))),
			want: Info{Codec: "ALAC", BitDepth: 24, SampleRate: 192_000},
		},
		{
			name: "alac version 1", file: m4a(alac(1, entryV1Extra, alacConfig(16, 44_100))),
			want: Info{Codec: "ALAC", BitDepth: 16, SampleRate: 44_100},
		},
		{
			name: "alac version 2", file: m4a(alac(2, entryV2Extra, alacConfig(20, 88_200))),
			want: Info{Codec: "ALAC", BitDepth: 20, SampleRate: 88_200},
		},
		{name: "alac version 3", file: m4a(alac(3, 0, alacConfig(16, 44_100))), want: Info{Codec: "ALAC"}},
		{name: "alac without config", file: m4a(alac(0, 0, nil)), want: Info{Codec: "ALAC"}},
		{name: "alac short config", file: m4a(alac(0, 0, mp4test.Box(alacType, make([]byte, 8)))), want: Info{Codec: "ALAC"}},
		{
			name: "aac", file: m4a(track(mp4test.Box(mp4aType, sampleEntry(0, 16, 44_100, 0)))),
			want: Info{Codec: "AAC", SampleRate: 44_100},
		},
		{
			name: "aac version 2", file: m4a(track(mp4test.Box(mp4aType, sampleEntry(2, 16, 1, entryV2Extra)))),
			want: Info{Codec: "AAC"},
		},
		{
			name: "after cover art",
			file: m4a(track(mp4test.Box("jpeg", make([]byte, 40))), alac(0, 0, alacConfig(16, 48_000))),
			want: Info{Codec: "ALAC", BitDepth: 16, SampleRate: 48_000},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			info, err := probeBytes(t, tt.file)
			require.NoError(t, err)
			assert.Equal(t, tt.want, info)
		})
	}
}

// TestMP4Unrecognized covers MP4 files the probe cannot read:
//   - no movie box.
//   - no audio track.
//   - a track without a sample description.
//   - a box smaller than its header.
//   - a box larger than its parent.
//   - a box that runs to the end of a file that is cut off.
//   - a 64-bit size beyond any file.
//   - a 64-bit size cut off by the end of the file.
//   - more boxes before the movie box than a probe reads.
func TestMP4Unrecognized(t *testing.T) {
	t.Parallel()

	ftyp := mp4test.Box("ftyp", []byte("M4A \x00\x00\x02\x00"))

	many := slices.Clone(ftyp)
	for range maxBoxes {
		many = append(many, mp4test.Box("free")...)
	}

	tiny := slices.Concat(ftyp, []byte{0, 0, 0, 4}, []byte("free"))
	huge := slices.Concat(ftyp, mp4test.Box("moov", []byte{0, 0, 1, 0}, []byte("trak")))
	toEnd := slices.Concat(ftyp, []byte{0, 0, 0, 0}, []byte("moov"), mp4test.Box("trak")[:6])
	beyond := slices.Concat(ftyp, binary.BigEndian.AppendUint32(nil, 1), []byte("mdat"),
		binary.BigEndian.AppendUint64(nil, 1<<63+5))
	cutSize := slices.Concat(ftyp, binary.BigEndian.AppendUint32(nil, 1), []byte("mdat"), []byte{0, 0})

	// tests maps each case to its file.
	tests := map[string][]byte{
		"no moov":      slices.Concat(ftyp, mp4test.Box("mdat", make([]byte, 64))),
		"no audio":     m4a(track(mp4test.Box("mp4v", make([]byte, 40)))),
		"no stsd":      m4a(mp4test.Box("trak", mp4test.Box("mdia", mp4test.Box("minf")))),
		"tiny box":     tiny,
		"huge box":     huge,
		"runs to end":  toEnd,
		"beyond files": beyond,
		"cut size":     cutSize,
		"too many":     many,
	}

	for name, file := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := probeBytes(t, file)
			require.ErrorIs(t, err, ErrUnrecognized)
		})
	}
}
