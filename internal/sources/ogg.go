// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/audio/codecs"
	"github.com/nicholas-fedor/gofi/internal/media"
)

// peekedBody is a stream's body with the bytes read to name its codec put back in front.
type peekedBody struct {
	io.Reader
	io.Closer
}

// oggCodec reads the start of an Ogg body to name its codec, as [codecs.Sniff] does, and
// hands back a body that reads from the start again. A file seeks back to its start, and a
// stream that cannot seek gets the bytes put back in front of it.
//
// Parameters:
//   - body: the body.
//
// Returns:
//   - [io.ReadCloser]: the body, from its start.
//   - media.Codec: the codec.
//   - error: the read or seek failure.
func oggCodec(body io.ReadCloser) (io.ReadCloser, media.Codec, error) {
	head := make([]byte, 0, codecs.SniffSize)

	read, err := io.ReadFull(body, head[:cap(head)])
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return nil, media.CodecUnknown, fmt.Errorf("read Ogg stream: %w", err)
	}

	head = head[:read]

	codec := codecs.Sniff(head)

	if seeker, seeks := body.(io.Seeker); seeks {
		_, err = seeker.Seek(0, io.SeekStart)
		if err != nil {
			return nil, media.CodecUnknown, fmt.Errorf("rewind Ogg stream: %w", err)
		}

		return body, codec, nil
	}

	return peekedBody{Reader: io.MultiReader(bytes.NewReader(head), body), Closer: body}, codec, nil
}
