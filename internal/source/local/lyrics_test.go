// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package local

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local/tags"
)

// The lyrics in the local fixtures.
const (
	// syncedLRC is LRC text of two lines, sung 1 and 2.5 seconds in.
	syncedLRC = "[ti:Roads]\n[00:01.00]Oh, can't anybody see\n[00:02.50]We've got a war to fight\n"
	// plainText is plain lyrics of two lines.
	plainText = "Oh, can't anybody see\nWe've got a war to fight"
)

// mp3WithLyrics writes an MP3 file whose ID3v2.3 tag holds text in a USLT frame, in Latin-1 with no
// description, followed by bytes in place of the audio.
//
// Parameters:
//   - t: the test.
//   - path: the file to write.
//   - text: the frame's lyrics, in ASCII.
func mp3WithLyrics(t *testing.T, path, text string) {
	t.Helper()

	body := append([]byte{0, 'e', 'n', 'g', 0}, text...)
	frame := append([]byte("USLT"), binary.BigEndian.AppendUint32(nil, uint32(len(body)))...)
	frame = append(append(frame, 0, 0), body...)

	size := len(frame)
	file := make([]byte, 0, 10+size+64)
	file = append(file, 'I', 'D', '3', 3, 0, 0, byte(size>>21&0x7f), byte(size>>14&0x7f), byte(size>>7&0x7f),
		byte(size&0x7f))
	file = append(file, frame...)

	require.NoError(t, os.WriteFile(path, append(file, make([]byte, 64)...), 0o600))
}

// flacWithLyrics writes a FLAC file whose one metadata block is a Vorbis comment block holding
// text in a LYRICS comment.
//
// Parameters:
//   - t: the test.
//   - path: the file to write.
//   - text: the comment's lyrics.
func flacWithLyrics(t *testing.T, path, text string) {
	t.Helper()

	comment := "LYRICS=" + text
	block := binary.LittleEndian.AppendUint32(nil, uint32(len("gofi")))
	block = append(block, "gofi"...)
	block = binary.LittleEndian.AppendUint32(block, 1)
	block = binary.LittleEndian.AppendUint32(block, uint32(len(comment)))
	block = append(block, comment...)

	head := []byte{0x80 | 4, byte(len(block) >> 16), byte(len(block) >> 8), byte(len(block))}

	require.NoError(t, os.WriteFile(path, append(append([]byte("fLaC"), head...), block...), 0o600))
}

// writeFile writes text to a file in dir and returns the file's path.
//
// Parameters:
//   - t: the test.
//   - dir: the folder.
//   - name: the file's name.
//   - text: its contents.
//
// Returns:
//   - string: the path.
func writeFile(t *testing.T, dir, name, text string) string {
	t.Helper()

	path := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(path, []byte(text), 0o600))

	return path
}

// TestLyrics covers a local track's lyrics from its sidecar and its tags.
//
// Synced lyrics are chosen over plain ones, and of two alike the sidecar's are chosen. ID3v2 USLT
// frames and Vorbis LYRICS comments both hold them, and a file without readable tags or a sidecar
// has none.
func TestLyrics(t *testing.T) {
	t.Parallel()

	synced := catalog.ParseLyrics(syncedLRC)
	plain := catalog.ParseLyrics(plainText)
	sidecarPlain := catalog.ParseLyrics("Sidecar words")

	require.True(t, synced.Synced)
	require.False(t, plain.Synced)

	tests := []struct {
		// setup writes the track into dir and returns its path.
		setup func(t *testing.T, dir string) string
		name  string
		want  catalog.Lyrics
	}{
		{
			name: "synced sidecar over plain tags", want: synced,
			setup: func(t *testing.T, dir string) string {
				t.Helper()
				writeFile(t, dir, "Roads.lrc", syncedLRC)
				mp3WithLyrics(t, filepath.Join(dir, "Roads.mp3"), "Tag words")

				return filepath.Join(dir, "Roads.mp3")
			},
		},
		{
			name: "synced tags over a plain sidecar", want: synced,
			setup: func(t *testing.T, dir string) string {
				t.Helper()
				writeFile(t, dir, "Roads.lrc", "Sidecar words")
				flacWithLyrics(t, filepath.Join(dir, "Roads.flac"), syncedLRC)

				return filepath.Join(dir, "Roads.flac")
			},
		},
		{
			name: "plain sidecar over plain tags", want: sidecarPlain,
			setup: func(t *testing.T, dir string) string {
				t.Helper()
				writeFile(t, dir, "Roads.lrc", "Sidecar words")
				mp3WithLyrics(t, filepath.Join(dir, "Roads.mp3"), plainText)

				return filepath.Join(dir, "Roads.mp3")
			},
		},
		{
			name: "plain tags", want: plain,
			setup: func(t *testing.T, dir string) string {
				t.Helper()
				mp3WithLyrics(t, filepath.Join(dir, "Roads.mp3"), plainText)

				return filepath.Join(dir, "Roads.mp3")
			},
		},
		{
			name: "synced sidecar of a file without tags", want: synced,
			setup: func(t *testing.T, dir string) string {
				t.Helper()
				writeFile(t, dir, "Roads.lrc", syncedLRC)

				return writeFile(t, dir, "Roads.wav", "RIFF")
			},
		},
		{
			name: "none", want: catalog.Lyrics{},
			setup: func(t *testing.T, dir string) string {
				t.Helper()

				return writeFile(t, dir, "Roads.ogg", "not audio")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			path := tt.setup(t, t.TempDir())

			got, err := Lyrics(t.Context(), &catalog.Track{Source: source.LocalKey, Ref: path})
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestLyricsFailures covers the tracks whose lyrics cannot be read. The causes are a relative path,
// a canceled context, a missing file, and a sidecar that is no regular file.
func TestLyricsFailures(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	track := writeFile(t, dir, "Roads.mp3", "audio")
	require.NoError(t, os.Mkdir(filepath.Join(dir, "Odd.lrc"), 0o700))
	odd := writeFile(t, dir, "Odd.mp3", "audio")

	canceled, cancel := context.WithCancel(t.Context())
	cancel()

	tests := []struct {
		ctx     context.Context //nolint:containedctx // Test input.
		wantErr error
		name    string
		ref     string
	}{
		{name: "relative path", ref: "Roads.mp3", wantErr: errRelativePath},
		{name: "canceled", ref: track, ctx: canceled, wantErr: context.Canceled},
		{name: "missing", ref: filepath.Join(dir, "Gone.mp3"), wantErr: os.ErrNotExist},
		{name: "sidecar folder", ref: odd, wantErr: errNotRegular},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := tt.ctx
			if ctx == nil {
				ctx = t.Context()
			}

			got, err := Lyrics(ctx, &catalog.Track{Source: source.LocalKey, Ref: tt.ref})
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, catalog.Lyrics{}, got)
		})
	}
}

// TestLyricsUnreadableTags covers a track that opens but whose tags cannot be read. It fails without
// a sidecar and gets the sidecar's lyrics with one. A track that is gone gets them too.
//
// The track links to the process's own memory, a regular file on Linux that opens and has nothing to
// read at its start.
func TestLyricsUnreadableTags(t *testing.T) {
	t.Parallel()

	if runtime.GOOS != "linux" {
		t.Skip("needs /proc")
	}

	path := filepath.Join(t.TempDir(), "Roads.mp3")
	require.NoError(t, os.Symlink("/proc/self/mem", path))

	track := &catalog.Track{Source: source.LocalKey, Ref: path}

	got, err := Lyrics(t.Context(), track)
	require.ErrorIs(t, err, tags.ErrUnreadable)
	assert.Equal(t, catalog.Lyrics{}, got)

	writeFile(t, filepath.Dir(path), "Roads.lrc", plainText)

	got, err = Lyrics(t.Context(), track)
	require.NoError(t, err)
	assert.Equal(t, catalog.ParseLyrics(plainText), got)

	require.NoError(t, os.Remove(path))

	got, err = Lyrics(t.Context(), track)
	require.NoError(t, err)
	assert.Equal(t, catalog.ParseLyrics(plainText), got)
}

// TestLyricsSidecarLimit covers a sidecar past 1 MiB, of which only the first MiB is read.
func TestLyricsSidecarLimit(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	padding := make([]byte, maxSidecar)

	for i := range padding {
		padding[i] = '\n'
	}

	writeFile(t, dir, "Long.lrc", "[00:01.00]first\n"+string(padding)+"[00:09.00]past the limit\n")
	track := writeFile(t, dir, "Long.mp3", "audio")

	got, err := Lyrics(t.Context(), &catalog.Track{Source: source.LocalKey, Ref: track})
	require.NoError(t, err)
	assert.Equal(t, []catalog.LyricLine{{Text: "first", Start: time.Second}}, got.Lines)
}
