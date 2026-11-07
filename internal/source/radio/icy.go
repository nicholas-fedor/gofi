// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/format"
)

// icyReader strips ICY metadata blocks out of a station's stream. After every metaint bytes of
// audio, a station sends one length byte, then that many 16-byte units of metadata text.
type icyReader struct {
	// src is the station's stream.
	src io.Reader
	// onTitle receives each new title. It must not block.
	onTitle func(title string)
	// title is the last title reported.
	title string
	// meta holds a metadata block while it is read.
	meta [maxMetaBytes]byte
	// metaint is the audio bytes between metadata blocks, or 0 when the station sends none.
	metaint int
	// left is the audio bytes before the next metadata block.
	left int
}

// ICY constants.
const (
	// metaUnit is the size of one unit of metadata length.
	metaUnit = 16
	// maxMetaBytes is the largest metadata block: 255 units.
	maxMetaBytes = 255 * metaUnit
	// titleKey starts the title field in metadata text.
	titleKey = "StreamTitle='"
	// fieldEnd ends a field in metadata text.
	fieldEnd = "';"
)

// newICYReader returns a reader of the audio in src.
//
// Parameters:
//   - src: the station's stream.
//   - metaint: the icy-metaint header value, or 0 when the station sends no metadata.
//   - onTitle: receives each new title, and must not block.
//
// Returns:
//   - *icyReader: the reader.
func newICYReader(src io.Reader, metaint int, onTitle func(title string)) *icyReader {
	return &icyReader{
		src: src, onTitle: onTitle, title: "", meta: [maxMetaBytes]byte{}, metaint: metaint, left: metaint,
	}
}

// Read returns audio bytes, reading past metadata blocks as they come.
//
// Parameters:
//   - dst: where the audio goes.
//
// Returns:
//   - int: how many bytes were read.
//   - error: a bare [io.EOF] at the end of the stream, [io.ErrUnexpectedEOF] inside a metadata
//     block, or the stream's failure.
func (r *icyReader) Read(dst []byte) (int, error) {
	if r.metaint <= 0 {
		return r.src.Read(dst) //nolint:wrapcheck // io.EOF must stay bare.
	}

	if len(dst) == 0 {
		return 0, nil
	}

	if r.left == 0 {
		err := r.readMeta()
		if err != nil {
			return 0, err
		}

		r.left = r.metaint
	}

	n, err := r.src.Read(dst[:min(len(dst), r.left)])

	r.left -= n

	return n, err //nolint:wrapcheck // io.EOF must stay bare.
}

// readMeta reads one metadata block and reports its title when it changed.
//
// Returns:
//   - error: [io.EOF] when the stream ends cleanly before the block, [io.ErrUnexpectedEOF]
//     inside it, or the stream's failure.
func (r *icyReader) readMeta() error {
	_, err := io.ReadFull(r.src, r.meta[:1])
	if err != nil {
		return err //nolint:wrapcheck // io.EOF must stay bare.
	}

	size := int(r.meta[0]) * metaUnit
	if size == 0 {
		return nil
	}

	_, err = io.ReadFull(r.src, r.meta[:size])
	if errors.Is(err, io.EOF) {
		return io.ErrUnexpectedEOF
	}

	if err != nil {
		return fmt.Errorf("read stream metadata: %w", err)
	}

	title := streamTitle(string(r.meta[:size]))
	if title != "" && title != r.title {
		r.title = title
		r.onTitle(title)
	}

	return nil
}

// streamTitle returns the StreamTitle field of metadata text, as [format.CleanText] cleans it. The
// value ends at the first "';", so titles holding apostrophes survive.
//
// Parameters:
//   - meta: the metadata text, padded with NUL bytes.
//
// Returns:
//   - string: the title, or "" when there is none.
func streamTitle(meta string) string {
	meta = strings.TrimRight(meta, "\x00")

	start := strings.Index(meta, titleKey)
	if start < 0 {
		return ""
	}

	value := meta[start+len(titleKey):]

	end := strings.Index(value, fieldEnd)
	if end >= 0 {
		value = value[:end]
	} else {
		value = strings.TrimSuffix(value, "'")
	}

	return format.CleanText(value, maxText)
}
