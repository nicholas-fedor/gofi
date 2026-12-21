// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package seek

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// FuzzFind covers working out a splice from any file a server sends.
//
// The seed corpus holds an MP3 file with an ID3v2 tag and a Xing table of contents, one whose Xing
// header declares 2^32-1 frames, one without either, a WAV file, and the WebM and fragmented MP4
// fixtures.
//
// Whatever the bytes, Find does not panic and keeps to its budget of header fetches. A plan it
// returns names its codec and starts at a byte inside the file, past the header it puts in front.
// Its times are not negative, and it starts no later than the offset asked for.
func FuzzFind(f *testing.F) {
	toc := make([]byte, mp3TOCSize)
	for i := range toc {
		toc[i] = byte(i * 2)
	}

	tagged, _ := makeMP3(mp3Options{toc: toc, frames: 20, declared: 0, tag: 64})
	huge, _ := makeMP3(mp3Options{toc: toc, frames: 20, declared: 1<<32 - 1, tag: 0})
	plain, _ := makeMP3(mp3Options{toc: nil, frames: 20, declared: 0, tag: 0})
	wav, _ := makeWAV(4410)

	for _, seed := range [][]byte{tagged, huge, plain, wav} {
		f.Add(seed, int64(time.Second))
	}

	f.Add(huge, int64(10*time.Hour))

	for _, name := range []string{"dash.webm", "dash.m4a", "cues-end.webm"} {
		data, err := os.ReadFile(filepath.Join("testdata", name))
		require.NoError(f, err)

		f.Add(data[:min(len(data), 4<<10)], int64(time.Second))
	}

	f.Fuzz(func(t *testing.T, data []byte, offset int64) {
		fake := &fakeFile{contentType: "", data: data, asked: nil, whole: false}
		ask := max(time.Duration(offset), 0)

		plan, err := Find(t.Context(), fake, ask)

		require.LessOrEqual(t, len(fake.requests()), 1+maxFetches, "the header keeps to its fetches")

		if err != nil {
			require.Nil(t, plan)

			return
		}

		require.NotEmpty(t, plan.Codec)
		require.GreaterOrEqual(t, plan.First, int64(0))
		require.Less(t, plan.First, int64(len(data)), "the range starts at a byte the file holds")
		require.GreaterOrEqual(t, plan.First, int64(len(plan.prefix)), "the range starts past the header")
		require.GreaterOrEqual(t, plan.Start, time.Duration(0))
		require.LessOrEqual(t, plan.Start, ask, "the range starts no later than asked")
		require.GreaterOrEqual(t, plan.Length, time.Duration(0))
	})
}
