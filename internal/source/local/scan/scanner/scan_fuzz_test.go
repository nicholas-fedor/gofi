// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scanner

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/dhowden/tag"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/source/local"
	"github.com/nicholas-fedor/gofi/internal/source/local/tags"
)

// Limits of the tag fuzz targets.
const (
	// maxTagInput is the size of the largest file that the fuzz target for tags reads.
	maxTagInput = 1 << 16
	// tagSeedSize is how much of each tagged fixture seeds the corpus.
	tagSeedSize = 1 << 14
	// fallbackTitle is the title a track holds before its tags are applied, as its file name
	// gives it.
	fallbackTitle = "file name"
)

// errTagPanicked is the failure of a tag read that panicked, as the scanner turns it into the
// file's failure.
var errTagPanicked = errors.New("the tag reader panicked")

// FuzzReadTags feeds arbitrary bytes to the tag reader as a local file. Then it applies the tags
// it reads to a track and reads its gain data and cover, as a scan and the cover lookup do. The
// tag read runs under a recover, as [Scanner] reads each file. A hang or a panic in gofi's
// handling of the tags fails the run.
//
// A track keeps a title, its file name when the tags name none. Every text field it takes from
// the tags is trimmed. Gain data passes only values [audio.NewGain] keeps: gains within
// 50 dB and peaks above 0 and up to 10.
//
// The seed corpus contains the first 16 KiB of each tagged fixture, which covers ID3v2, Vorbis
// comments in FLAC and Ogg, Opus tags, MP4 atoms and embedded pictures. It also contains synthetic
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

		meta, err := readTagsRecovered(data)
		if err != nil {
			return
		}

		var track local.Track

		track.Title = fallbackTitle

		applyTags(&track, meta)
		checkTagged(t, &track)
		checkGain(t, tags.Gain(meta))

		_ = meta.Picture()
	})
}

// FuzzInPathOrder checks that two entries of one folder sort as the paths under them do: a
// folder by its name and the separator that follows it in those paths, and a file by its name.
//
// The seed corpus holds names where one starts with the other, as folders and as files, with the
// next byte below, at and above the separator.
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

// FuzzLeadingNumber checks that a track or disc number parsed from a raw tag is never negative,
// and that a number it finds is the one the text gives before any slash.
//
// The seed corpus contains plain numbers, the "1/11" form with spaces, negative and huge numbers,
// a slash alone and empty text.
func FuzzLeadingNumber(f *testing.F) {
	for _, seed := range []string{"7", " 1 / 11", "-3/10", "99999999999999999999", "/", "", "0x1f", "+5"} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, text string) {
		n := leadingNumber(text)
		if n < 0 {
			t.Fatalf("parsed %q as %d", text, n)
		}

		if n == 0 {
			return
		}

		before, _, _ := strings.Cut(strings.TrimSpace(text), "/")

		want, err := strconv.Atoi(strings.TrimSpace(before))
		if err != nil || want != n {
			t.Fatalf("parsed %q as %d", text, n)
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

// flacWithComments returns a FLAC file of a STREAMINFO block and a Vorbis comment block.
//
// Parameters:
//   - comments: the comments, each a NAME=value pair.
//
// Returns:
//   - []byte: the file.
func flacWithComments(comments ...string) []byte {
	var body bytes.Buffer

	writeLE32 := func(n int) {
		body.Write([]byte{byte(n), byte(n >> 8), byte(n >> 16), byte(n >> 24)})
	}

	writeLE32(len("gofi"))
	body.WriteString("gofi")
	writeLE32(len(comments))

	for _, comment := range comments {
		writeLE32(len(comment))
		body.WriteString(comment)
	}

	const (
		streamInfo     = 0
		vorbisComment  = 4
		lastBlock      = 0x80
		streamInfoSize = 34
	)

	file := []byte("fLaC")
	file = append(file, streamInfo, 0, 0, streamInfoSize)
	file = append(file, make([]byte, streamInfoSize)...)
	file = append(file, lastBlock|vorbisComment, byte(body.Len()>>16), byte(body.Len()>>8), byte(body.Len()))

	return append(file, body.Bytes()...)
}

// readTagsRecovered reads a file's tags as gofi does, after the picture check. A panic of the tag
// reader becomes the failure it returns.
//
// Parameters:
//   - data: the file.
//
// Returns:
//   - [tag.Metadata]: the tags, or nil on failure.
//   - error: the read failure, or a failure that says the tag reader panicked.
func readTagsRecovered(data []byte) (meta tag.Metadata, err error) {
	defer func() {
		if cause := recover(); cause != nil {
			meta, err = nil, fmt.Errorf("%w: %v", errTagPanicked, cause)
		}
	}()

	return tags.Read(bytes.NewReader(data))
}

// checkTagged fails the run for a track whose tags were applied unsafely.
//
// Parameters:
//   - t: the fuzz run.
//   - track: the track, with its tags applied.
func checkTagged(t *testing.T, track *local.Track) {
	t.Helper()

	if track.Title == "" {
		t.Fatal("the track lost its title")
	}

	for _, text := range []string{track.Title, track.Artist, track.Album, track.AlbumArtist, track.Genre} {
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
