// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"mime"
	"strconv"
	"strings"

	"github.com/dhowden/tag"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/header"
	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// Tags are what a file's tags say of its track. A text is "" and a number is 0 when the file has no
// such tag.
type Tags struct {
	// SortNames are the sort tags, such as ARTISTSORT.
	SortNames catalog.SortNames
	// Title is the track's title.
	Title string
	// Artist is the track's artist.
	Artist string
	// Album is the album's title.
	Album string
	// AlbumArtist is the album's artist.
	AlbumArtist string
	// Genre is the track's genre.
	Genre string
	// Lyrics are the track's lyrics, as plain text or LRC.
	Lyrics string
	// Gain is the ReplayGain data, with the values the tags do not give flagged.
	Gain audio.Gain
	// Track is the track's number on its disc.
	Track int
	// Disc is the disc's number in the album.
	Disc int
	// Year is the year of the release.
	Year int
}

// Picture is a picture in a file's tags.
type Picture struct {
	// MediaType is the picture's media type, or "" when the tags name none.
	MediaType string
	// Data is the image, or nil for no picture.
	Data []byte
}

// watchedFile is a file that keeps the failure of its reads and seeks, which a tag reader can lose.
type watchedFile struct {
	io.ReadSeeker

	// err is the last failure of the file other than its end, or nil.
	err error
}

// Cover reads the cover in a file's tags. It is the front cover when a FLAC file says which picture
// that is.
//
// Parameters:
//   - file: the file, at any offset.
//
// Returns:
//   - Picture: the cover, or the zero Picture for a file whose tags are missing, malformed, or
//     without a picture.
//   - error: the failure to read the file, which may have tags that a later read finds.
func Cover(file io.ReadSeeker) (Picture, error) {
	src := &watchedFile{ReadSeeker: file, err: nil}

	head, err := src.head()
	if err != nil {
		return Picture{}, err
	}

	if isFLAC(head) {
		return flacCover(src)
	}

	meta, err := libraryTags(src, head)
	if err != nil || meta == nil || meta.Picture() == nil {
		return Picture{}, err
	}

	found := meta.Picture()

	return Picture{
		MediaType: cmp.Or(found.MIMEType, mime.TypeByExtension("."+strings.ToLower(found.Ext))), Data: found.Data,
	}, nil
}

// Read reads a file's tags. It leaves a picture out.
//
// Parameters:
//   - file: the file, at any offset.
//
// Returns:
//   - Tags: the tags, or the zero Tags for a file whose tags are missing or malformed.
//   - error: the failure to read the file, which may have tags that a later read finds.
func Read(file io.ReadSeeker) (Tags, error) {
	src := &watchedFile{ReadSeeker: file, err: nil}

	head, err := src.head()
	if err != nil {
		return Tags{}, err
	}

	if isFLAC(head) {
		return flacTags(src)
	}

	meta, err := libraryTags(src, head)
	if err != nil || meta == nil {
		return Tags{}, err
	}

	raw := meta.Raw()
	track, _ := meta.Track()
	disc, _ := meta.Disc()

	return Tags{
		SortNames: sortNames(raw), Title: strings.TrimSpace(meta.Title()), Artist: strings.TrimSpace(meta.Artist()),
		Album: strings.TrimSpace(meta.Album()), AlbumArtist: strings.TrimSpace(meta.AlbumArtist()),
		Genre: strings.TrimSpace(meta.Genre()), Lyrics: meta.Lyrics(), Gain: gain(raw),
		// The tag library parses a number in a Vorbis comment as a plain integer, which turns the common
		// "1/11" form into 0, so the raw comment is parsed then.
		Track: cmp.Or(track, leadingNumber(raw["tracknumber"])), Disc: cmp.Or(disc, leadingNumber(raw["discnumber"])),
		Year: meta.Year(),
	}, nil
}

// Read reads from the file and keeps a failure.
//
// Parameters:
//   - buf: the buffer to fill.
//
// Returns:
//   - int: how many bytes were read.
//   - error: [io.EOF] at the file's end, or the failure.
func (f *watchedFile) Read(buf []byte) (int, error) {
	count, err := f.ReadSeeker.Read(buf)
	if err != nil && !errors.Is(err, io.EOF) {
		f.err = err
	}

	return count, err //nolint:wrapcheck // io.EOF must stay bare.
}

// Seek moves in the file and keeps a failure of the file itself.
//
// A damaged tag can lead to a place before the file's start, and so can a search for a tag at the end of a
// tiny file. Such a seek fails too, but the file still reads.
//
// Parameters:
//   - offset: how far to move.
//   - whence: where to move from, such as [io.SeekStart].
//
// Returns:
//   - int64: the new offset.
//   - error: the failure. The offset stays the same then.
func (f *watchedFile) Seek(offset int64, whence int) (int64, error) {
	at, err := f.ReadSeeker.Seek(offset, whence)
	if err != nil {
		f.checkSeeks()
	}

	return at, err //nolint:wrapcheck // The tag readers name the failure.
}

// checkSeeks keeps a failure when the file cannot seek to its end and back.
func (f *watchedFile) checkSeeks() {
	at, err := f.ReadSeeker.Seek(0, io.SeekCurrent)
	if err == nil {
		_, err = f.ReadSeeker.Seek(0, io.SeekEnd)
	}

	if err == nil {
		_, err = f.ReadSeeker.Seek(at, io.SeekStart)
	}

	if err != nil {
		f.err = err
	}
}

// failure returns the failure of the file.
//
// Returns:
//   - error: the last failure, or nil.
func (f *watchedFile) failure() error {
	if f.err != nil {
		return fmt.Errorf("read tags: %w", f.err)
	}

	return nil
}

// head reads the file's start.
//
// Returns:
//   - []byte: enough of the file for [header.Sniff], or a shorter file whole.
//   - error: the failure to read the file.
func (f *watchedFile) head() ([]byte, error) {
	err := f.rewind()
	if err != nil {
		return nil, err
	}

	head := make([]byte, 0, header.SniffSize)

	read, err := io.ReadFull(f, head[:cap(head)])
	if err != nil && f.err != nil {
		return nil, f.failure()
	}

	return head[:read], nil
}

// rewind goes back to the file's start.
//
// Returns:
//   - error: the seek failure.
func (f *watchedFile) rewind() error {
	_, err := f.Seek(0, io.SeekStart)
	if err != nil {
		return fmt.Errorf("read tags: %w", err)
	}

	return nil
}

// leadingNumber parses the number before an optional "/total", or returns 0.
//
// Parameters:
//   - raw: the raw comment, which counts as 0 unless it is text.
//
// Returns:
//   - int: the number, or 0.
func leadingNumber(raw any) int {
	text, ok := raw.(string)
	if !ok {
		return 0
	}

	number, _, _ := strings.Cut(strings.TrimSpace(text), "/")

	n, err := strconv.Atoi(strings.TrimSpace(number))
	if err != nil || n < 0 {
		return 0
	}

	return n
}

// libraryTags reads the tags of a file other than FLAC, once its pictures are checked.
//
// The tag library allocates the length a picture in a Vorbis comment declares before it reads the
// picture, so a small file that declares gigabytes would take that much memory. A file whose
// picture declares more than its comment holds counts as malformed.
//
// Parameters:
//   - src: the file.
//   - head: the file's start.
//
// Returns:
//   - [tag.Metadata]: the tags, or nil for missing or malformed ones.
//   - error: the failure to read the file.
//
//nolint:ireturn // The tag library returns its tags as an interface.
func libraryTags(src *watchedFile, head []byte) (tag.Metadata, error) {
	err := src.rewind()
	if err != nil {
		return nil, err
	}

	if bytes.HasPrefix(head, []byte(header.OggMagic)) {
		// A failed read leaves the picture unchecked.
		if hugePicture(src) || src.err != nil {
			return nil, src.failure()
		}

		err = src.rewind()
		if err != nil {
			return nil, err
		}
	}

	meta, err := tag.ReadFrom(src)
	if err != nil || src.err != nil {
		return nil, src.failure()
	}

	return meta, nil
}
