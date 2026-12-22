// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"errors"
	"fmt"
	"io"

	"github.com/dhowden/tag"
)

// watchedFile is a file that keeps the failure of its reads, which the tag reader can lose.
type watchedFile struct {
	io.ReadSeeker

	// err is the last failure of a read other than the file's end, or nil.
	err error
}

// ErrUnreadable is the failure of a file that could not be read, such as on a network share that is
// away. The file may have tags that a later read finds.
var ErrUnreadable = errors.New("the file could not be read")

// Read reads a file's tags, once its pictures are checked.
//
// The tag reader allocates the length a FLAC or Vorbis picture block declares before it reads the
// picture, so a small file that declares gigabytes would take that much memory. A file whose
// picture declares more than its block holds is refused.
//
// Parameters:
//   - file: the file, at any offset.
//
// Returns:
//   - [tag.Metadata]: the tags.
//   - error: [ErrUnreadable] with the read's failure, the failure of a picture that declares more
//     bytes than the file holds, or the failure of missing or malformed tags.
//
//nolint:ireturn // The tag reader returns its tags as an interface.
func Read(file io.ReadSeeker) (tag.Metadata, error) {
	src := &watchedFile{ReadSeeker: file, err: nil}

	_, err := src.Seek(0, io.SeekStart)
	if err != nil {
		return nil, fmt.Errorf("read tags: %w", err)
	}

	err = checkPictures(src)
	if err != nil {
		return nil, err
	}

	_, err = src.Seek(0, io.SeekStart)
	if err != nil {
		return nil, fmt.Errorf("read tags: %w", err)
	}

	meta, err := tag.ReadFrom(src)
	if src.err != nil {
		err = src.err
	}

	if err != nil {
		return nil, fmt.Errorf("read tags: %w", err)
	}

	return meta, nil
}

// Read reads from the file and keeps a failure.
//
// Parameters:
//   - buf: the buffer to fill.
//
// Returns:
//   - int: how many bytes were read.
//   - error: [io.EOF] at the file's end, or [ErrUnreadable] with the read's failure.
func (f *watchedFile) Read(buf []byte) (int, error) {
	count, err := f.ReadSeeker.Read(buf)
	if err != nil && !errors.Is(err, io.EOF) {
		err = fmt.Errorf("%w: %w", ErrUnreadable, err)
		f.err = err
	}

	return count, err
}
