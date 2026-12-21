// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/format"
)

// icyReader strips ICY metadata blocks out of a station's stream. After every metaint bytes of
// audio, a station sends one length byte and then that many 16-byte units of metadata text.
type icyReader struct {
	// src is the station's stream.
	src io.Reader
	// onAir receives each change of what is on air, and must not block.
	onAir func(now audio.OnAir)
	// reported is what was last reported on air.
	reported audio.OnAir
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
	// maxMetaBytes is the largest metadata block, 255 units.
	maxMetaBytes = 255 * metaUnit
	// titleKey starts the title field in metadata text.
	titleKey = "StreamTitle='"
	// artKey starts the field in metadata text that links to art for what is on air.
	artKey = "StreamUrl='"
	// maxLink is the longest art link kept, in bytes.
	maxLink = 2048
	// fieldEnd ends a field in metadata text.
	fieldEnd = "';"
)

// newICYReader returns a reader of the audio in a station's stream.
//
// Parameters:
//   - src: the station's stream.
//   - metaint: the icy-metaint header value, or 0 when the station sends no metadata.
//   - onAir: receives each change of what is on air, and must not block.
//
// Returns:
//   - *icyReader: the reader.
func newICYReader(src io.Reader, metaint int, onAir func(now audio.OnAir)) *icyReader {
	return &icyReader{
		src: src, onAir: onAir, reported: audio.OnAir{}, meta: [maxMetaBytes]byte{}, metaint: metaint, left: metaint,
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

// readMeta reads one metadata block and reports what is on air when its title or its art changed,
// but nothing for a block without a title.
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

	meta := string(r.meta[:size])
	now := audio.OnAir{
		Title: format.CleanText(metaField(meta, titleKey), maxText), Art: artLink(metaField(meta, artKey)),
	}

	if now.Title != "" && now != r.reported {
		r.reported = now
		r.onAir(now)
	}

	return nil
}

// metaField returns a field of metadata text. The value ends at the first "';", so values holding
// apostrophes survive.
//
// Parameters:
//   - meta: the metadata text, padded with NUL bytes.
//   - key: the start of the field, such as StreamTitle='.
//
// Returns:
//   - string: the raw value, or "" when the text has no such field.
func metaField(meta, key string) string {
	meta = strings.TrimRight(meta, "\x00")

	start := strings.Index(meta, key)
	if start < 0 {
		return ""
	}

	value := meta[start+len(key):]

	before, _, ok := strings.Cut(value, fieldEnd)
	if ok {
		return before
	}

	return strings.TrimSuffix(value, "'")
}

// artLink returns the StreamUrl field of metadata text as a link to art. It takes only an absolute
// http or https link to a host, without a user name or password, of at most 2,048 bytes.
//
// Parameters:
//   - raw: the field's value.
//
// Returns:
//   - string: the link, or "" when the value is no such link.
func artLink(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > maxLink {
		return ""
	}

	link, err := url.Parse(raw)
	if err != nil || (link.Scheme != "http" && link.Scheme != "https") || link.Host == "" || link.User != nil {
		return ""
	}

	return link.String()
}
