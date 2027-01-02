// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scanner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/flactest"
	"github.com/nicholas-fedor/gofi/internal/source/local/tags"
)

// Limits of the tag fuzz targets.
const (
	// maxTagInput is the size of the largest file that the fuzz target for tags reads.
	maxTagInput = 1 << 16
	// tagSeedSize is how much of each tagged fixture seeds the corpus.
	tagSeedSize = 1 << 14
)

// errTagPanicked is the failure of a tag read that panicked.
var errTagPanicked = errors.New("the tag reader panicked")

// FuzzReadTags feeds arbitrary bytes to the tag reader as a local file.
//
// The reads of the tags and the cover run under a recover, while a hang fails the run.
//
// Every text field a track takes from the tags is trimmed. Gain data passes only values [audio.NewGain] keeps, which are gains
// within 50 dB and peaks above 0 and up to 10.
//
// The seed corpus contains the first 16 KiB of each tagged fixture, which covers ID3v2, Vorbis
// comments in FLAC and Ogg, Opus tags, MP4 atoms, and embedded pictures. It also contains synthetic
// FLAC files whose Vorbis comments give loudness tags and track numbers in the "1/11" form.
func FuzzReadTags(f *testing.F) {
	addTagFixtures(f)
	f.Add(flacWithComments("TRACKNUMBER= 3/11", "DISCNUMBER=x/2", "REPLAYGAIN_TRACK_GAIN=-7,10 dB",
		"REPLAYGAIN_TRACK_PEAK=0.98", "R128_TRACK_GAIN=-512", "TITLE=  "))
	f.Add(flacWithComments("REPLAYGAIN_ALBUM_GAIN=+999 dB", "REPLAYGAIN_ALBUM_PEAK=NaN", "tracknumber=-4"))

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > maxTagInput {
			return
		}

		found, err := readTagsRecovered(t.Context(), data)
		if err != nil {
			return
		}

		checkTagged(t, &found)
		checkGain(t, found.Gain)
	})
}

// FuzzInPathOrder checks that two entries of one folder sort as the paths under them do. A folder
// sorts by its name and the separator that follows it in those paths, and a file by its name.
//
// The seed corpus has names where one starts with the other, as folders and as files, with the next
// byte below, at, and above the separator.
func FuzzInPathOrder(f *testing.F) {
	f.Add("Album", true, "Album (Deluxe)", true)
	f.Add("Album", true, "Album.flac", false)
	f.Add("Album", true, "Album0", true)
	f.Add("a", false, "a b", true)
	f.Add("a", true, "a", false)
	f.Add("", true, "a", false)

	f.Fuzz(func(t *testing.T, name string, dir bool, otherName string, otherDir bool) {
		if strings.ContainsRune(name+otherName, filepath.Separator) {
			t.Skip("a name holds no separator")
		}

		key := func(name string, dir bool) string {
			if dir {
				return name + string(filepath.Separator)
			}

			return name
		}

		want := strings.Compare(key(name, dir), key(otherName, otherDir))
		got := inPathOrder(namedEntry{name: name, dir: dir}, namedEntry{name: otherName, dir: otherDir})

		if (got < 0) != (want < 0) || (got > 0) != (want > 0) {
			t.Fatalf("inPathOrder(%q, %t, %q, %t) = %d, want the sign of %d", name, dir, otherName, otherDir, got, want)
		}
	})
}

// addTagFixtures adds the first 16 KiB of every audio fixture in the scan package's testdata to
// the corpus.
//
// Parameters:
//   - f: the fuzz test.
func addTagFixtures(f *testing.F) {
	f.Helper()

	err := filepath.WalkDir(filepath.Join("..", "testdata"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || audio.CodecForName(path) == audio.CodecUnknown {
			return err
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read fixture: %w", err)
		}

		f.Add(data[:min(len(data), tagSeedSize)])

		return nil
	})
	if err != nil {
		f.Fatalf("walk the fixtures: %v", err)
	}
}

// flacWithComments returns a FLAC file of one second of silence with Vorbis comments.
//
// Parameters:
//   - comments: the comments, each a NAME=value pair.
//
// Returns:
//   - []byte: the file.
func flacWithComments(comments ...string) []byte {
	made := flactest.File{
		Sample: nil, Metadata: []flactest.Block{flactest.VorbisComment(comments...)},
		Rate: 44_100, Channels: 2, BlockSize: 4096, Samples: 44_100,
	}

	file, _ := made.Encode()

	return file
}

// readTagsRecovered reads a file's tags and then its cover as gofi does. A panic of the tag reader
// becomes the failure it returns.
//
// Parameters:
//   - ctx: bounds the reads.
//   - data: the file.
//
// Returns:
//   - found: the tags, or the zero Tags on failure.
//   - err: the read failure, or a failure that says the tag reader panicked.
func readTagsRecovered(ctx context.Context, data []byte) (found tags.Tags, err error) {
	defer func() {
		if cause := recover(); cause != nil {
			found, err = tags.Tags{}, fmt.Errorf("%w: %v", errTagPanicked, cause)
		}
	}()

	file := bytes.NewReader(data)

	_, err = tags.Cover(ctx, file)
	if err != nil {
		return tags.Tags{}, err
	}

	return tags.Read(ctx, file)
}

// checkTagged fails the run for tags with untrimmed text.
//
// Parameters:
//   - t: the fuzz run.
//   - found: the tags.
func checkTagged(t *testing.T, found *tags.Tags) {
	t.Helper()

	for _, text := range []string{found.Title, found.Artist, found.Album, found.AlbumArtist, found.Genre} {
		if strings.TrimSpace(text) != text {
			t.Fatalf("kept the untrimmed text %q", text)
		}
	}
}

// checkGain fails the run for gain data that holds a value [audio.NewGain] does not keep.
//
// Parameters:
//   - t: the fuzz run.
//   - gain: the gain data.
func checkGain(t *testing.T, gain audio.Gain) {
	t.Helper()

	const (
		maxGainDB = 50
		maxPeak   = 10
	)

	badGain := func(known bool, db float64) bool {
		return known && (math.IsNaN(db) || math.Abs(db) > maxGainDB)
	}

	badPeak := func(known bool, peak float64) bool {
		return known && (!(peak > 0) || peak > maxPeak)
	}

	if badGain(gain.TrackGainKnown, gain.TrackGain) || badGain(gain.AlbumGainKnown, gain.AlbumGain) ||
		badPeak(gain.TrackPeakKnown, gain.TrackPeak) || badPeak(gain.AlbumPeakKnown, gain.AlbumPeak) {
		t.Fatalf("kept the gain data %+v", gain)
	}
}
