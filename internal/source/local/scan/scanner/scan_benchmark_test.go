// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scanner

import (
	"bytes"
	"database/sql"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source/local"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// benchTracks is how many tracks the index of the known-entries benchmark holds: 2,000 albums of
// 10 tracks, by 200 artists.
const benchTracks = 20_000

// benchFolders is how many folders the rescan benchmark copies the four readable fixture tracks
// into.
const benchFolders = 50

// Parts of the CBR MP3 fixture.
const (
	// mp3ID3End is where the fixture's ID3 tag ends and its first frame, LAME's Info frame,
	// starts.
	mp3ID3End = 44
	// mp3FramesAt is where the Info frame counts the stream's frames.
	mp3FramesAt = 65
	// mp3AudioStart is where the fixture's audio frames start, after the Info frame.
	mp3AudioStart = 226
	// mp3AudioFrames is how many audio frames the fixture holds.
	mp3AudioFrames = 22
	// mp3Repeats is how many times a long MP3 repeats the fixture's audio frames: four minutes,
	// and as many frames as a four-minute track at 44.1 kHz has.
	mp3Repeats = 418
)

// longMP3 writes an MP3 of four minutes: the fixture's ID3 tag and its audio frames repeated.
// The frames follow an Info frame that counts them, or none, so nothing gives the length away.
//
// Parameters:
//   - b: the benchmark, which removes the file when it ends.
//   - counted: whether the stream starts with the Info frame.
//
// Returns:
//   - string: the file's path.
func longMP3(b *testing.B, counted bool) string {
	b.Helper()

	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "audio", "testdata", "cbr-22k-mono.mp3"))
	require.NoError(b, err)

	data := bytes.Clone(raw[:mp3ID3End])

	if counted {
		info := bytes.Clone(raw[mp3ID3End:mp3AudioStart])
		binary.BigEndian.PutUint32(info[mp3FramesAt-mp3ID3End:], mp3AudioFrames*mp3Repeats)
		data = append(data, info...)
	}

	data = append(data, bytes.Repeat(raw[mp3AudioStart:], mp3Repeats)...)
	path := filepath.Join(b.TempDir(), "long.mp3")
	require.NoError(b, os.WriteFile(path, data, 0o600))

	return path
}

// BenchmarkReadTrack measures reading a new four-minute MP3 for the index: its header, its tags
// and its length, as the first scan of a library does for every file. Most encoders count the
// frames in an Info or Xing header, while a stream without one is read whole.
func BenchmarkReadTrack(b *testing.B) {
	for _, counted := range []bool{true, false} {
		name := map[bool]string{true: "info header", false: "frames only"}[counted]

		b.Run(name, func(b *testing.B) {
			path := longMP3(b, counted)

			b.ReportAllocs()

			for b.Loop() {
				file, err := os.Open(path)
				require.NoError(b, err)

				info, err := file.Stat()
				require.NoError(b, err)

				track, err := readTrack(b.Context(), file, path, info, nil)
				require.NoError(b, err)
				require.InDelta(b, 4*time.Minute.Seconds(), track.Duration.Seconds(), 5)
			}
		})
	}
}

// newBenchLibrary copies the FLAC, MP3, Ogg Vorbis and WAV fixture tracks into 50 album
// folders, five to an artist folder. Then it indexes them.
//
// Parameters:
//   - b: the benchmark, which removes the folders and closes the store when it ends.
//
// Returns:
//   - *store.Store: the index.
//   - string: the root of the copied tracks.
//   - int: how many tracks there are.
func newBenchLibrary(b *testing.B) (*store.Store, string, int) {
	b.Helper()

	files := []string{
		filepath.Join("Massive Attack", "Mezzanine", "01 Angel.flac"),
		filepath.Join("Massive Attack", "Mezzanine", "03 Teardrop.mp3"),
		filepath.Join("Björk", "Homogenic", "02 Jóga.ogg"),
		filepath.Join("Loose", "untagged demo.wav"),
	}

	root := b.TempDir()

	for i := range benchFolders {
		// A folder per album, under a folder per artist, as most libraries are laid out.
		folder := filepath.Join(root, fmt.Sprintf("Artist %02d", i/5), fmt.Sprintf("Album %02d", i))
		require.NoError(b, os.MkdirAll(folder, 0o700))

		for _, name := range files {
			data, err := os.ReadFile(filepath.Join("..", "testdata", "music", name))
			require.NoError(b, err)
			require.NoError(b, os.WriteFile(filepath.Join(folder, filepath.Base(name)), data, 0o600))
		}
	}

	db := newStore(b)

	_, err := New(db).Scan(b.Context(), []string{root})
	require.NoError(b, err)

	return db, root, benchFolders * len(files)
}

// BenchmarkRescan measures rescanning an index of 200 small FLAC, MP3, Ogg Vorbis and WAV
// tracks in the page cache, and reports the cost per file. An unchanged rescan only compares
// each file's size and change time with the index. The first scan of tracks indexed before
// formats were recorded also opens each file. It probes the file's header and records its
// format. The difference between the two is what the backfill costs per file. A touched rescan
// reads files whose change time moved but whose tags did not, as after a tool rewrote them. A
// full read, of files the index does not hold, shows what the probe adds to: tags, a decoder
// and an insert per file.
func BenchmarkRescan(b *testing.B) {
	db, root, tracks := newBenchLibrary(b)
	scanner := New(db)

	// benchmarks lists each kind of rescan, and how to set the index up before each one.
	benchmarks := []struct {
		// name names the case.
		name string
		// reset prepares the index for one rescan, or is nil when it needs nothing.
		reset func(b *testing.B)
	}{
		{name: "unchanged", reset: nil},
		{name: "backfill", reset: func(b *testing.B) {
			b.Helper()

			forget(b, db)
		}},
		{name: "touched", reset: func(b *testing.B) {
			b.Helper()

			require.NoError(b, db.Write(b.Context(), func(tx *sql.Tx) error {
				_, err := tx.ExecContext(b.Context(), "UPDATE tracks SET mtime = 0")

				return err
			}))
		}},
		{name: "full read", reset: func(b *testing.B) {
			b.Helper()

			require.NoError(b, db.Write(b.Context(), func(tx *sql.Tx) error {
				_, err := tx.ExecContext(b.Context(), "DELETE FROM tracks")

				return err
			}))
		}},
	}

	for _, bm := range benchmarks {
		b.Run(bm.name, func(b *testing.B) {
			for b.Loop() {
				if bm.reset != nil {
					b.StopTimer()
					bm.reset(b)
					b.StartTimer()
				}

				res, err := scanner.Scan(b.Context(), []string{root})
				require.NoError(b, err)
				require.Equal(b, tracks, res.Added+res.Updated+res.Unchanged)
			}

			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*tracks), "ns/file")
		})
	}
}

// BenchmarkEntriesUnder measures reading the index's entries for one album folder of a music
// folder of 20,000 tracks, which a scan of the folder a watch event names does as it walks it.
func BenchmarkEntriesUnder(b *testing.B) {
	db := newStore(b)
	scanner := New(db)

	tracks := make([]local.Track, 0, benchTracks)

	for i := range benchTracks {
		albumNo, trackNo := i/10, i%10+1
		folder := fmt.Sprintf("/music/Artist %03d/Album %04d", albumNo/10, albumNo)

		tracks = append(tracks, local.Track{
			Path: fmt.Sprintf("%s/%02d Track %d.flac", folder, trackNo, trackNo), Root: "/music",
			Title: fmt.Sprintf("Track %d", trackNo), Codec: "flac", Size: 1, TrackNo: trackNo,
		})
	}

	require.NoError(b, scanner.upsert(b.Context(), tracks))

	b.ReportAllocs()

	for b.Loop() {
		held := scanner.entriesUnder("/music", "Artist 010/Album 0105")

		require.NoError(b, held.rest(b.Context()))
		require.Len(b, held.gone, 10)
	}
}

// BenchmarkRescanCounted measures the rescan gofi makes as it starts, which reports its
// progress, over the index of BenchmarkRescan with every file unchanged.
func BenchmarkRescanCounted(b *testing.B) {
	db, root, tracks := newBenchLibrary(b)
	scanner := New(db)

	for b.Loop() {
		res, err := scanner.ScanCounted(b.Context(), []string{root}, func(int, int) {})
		require.NoError(b, err)
		require.Equal(b, tracks, res.Unchanged)
	}

	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*tracks), "ns/file")
}
