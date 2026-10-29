// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/media"
)

// Input is an encoded stream to decode.
type Input struct {
	// Body is the encoded audio, which the decoder takes over.
	Body io.ReadCloser
	// Path is the local file Body reads, for a decoder that reads a file by its path, or "".
	Path string
	// Codec is the format the bytes arrive in.
	Codec media.Codec
	// Rate is the stream's sample rate when its source says, or 0. A decoder of each file's own
	// rate decodes the stream at it.
	Rate int
}

// Decoder decodes the formats gofi has no native decoder for, as ffmpeg does.
type Decoder interface {
	// Decode starts decoding in, taking over its body.
	Decode(ctx context.Context, in Input) (*Decoded, error)
}

// wholeReader fills each read completely until the stream ends.
type wholeReader struct {
	io.ReadCloser
}

// Open decodes in by its codec. It decodes the codecs gofi decodes itself natively. It decodes
// the rest through external, or fails with [ErrNeedsFFmpeg] without it. An Ogg stream's first
// page names its codec. A WAV stream that cannot seek is read in whole frames, since the WAV
// decoder drops a frame cut short. Open takes over the body and closes it on failure.
//
// Parameters:
//   - ctx: bounds an external decode for as long as it plays.
//   - in: the stream.
//   - external: decodes the formats gofi has no native decoder for, or nil.
//
// Returns:
//   - *Decoded: the decoder.
//   - error: the decode failure.
func Open(ctx context.Context, in Input, external Decoder) (*Decoded, error) {
	codec, body := in.Codec, in.Body

	// An Ogg stream's type says only that it is Ogg, so its first page names the codec.
	if codec == media.CodecOgg {
		var err error

		body, codec, err = oggCodec(body)
		if err != nil {
			_ = in.Body.Close()

			return nil, fmt.Errorf("decode: %w", err)
		}
	}

	// The WAV decoder reads frames with one Read and drops a frame cut short. So a stream that
	// reads ahead and returns what it holds is read in whole frames. A file reads whole already.
	if _, seeks := body.(io.Seeker); codec == media.CodecWAV && !seeks {
		body = wholeReader{ReadCloser: body}
	}

	var (
		decoded *Decoded
		err     error
	)

	if codec != media.CodecUnknown && !Native(codec) && external != nil {
		decoded, err = external.Decode(ctx, Input{Body: body, Path: in.Path, Codec: codec, Rate: in.Rate})
	} else {
		decoded, err = Decode(ctx, body, codec)
	}

	if err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}

	return decoded, nil
}

// Read fills dst completely, unless the stream ends first.
//
// Parameters:
//   - dst: where the bytes go.
//
// Returns:
//   - int: how many bytes were read.
//   - error: a bare [io.EOF] at the end, or the stream's failure.
func (w wholeReader) Read(dst []byte) (int, error) {
	read, err := io.ReadFull(w.ReadCloser, dst)
	if errors.Is(err, io.ErrUnexpectedEOF) {
		// The last bytes come now, and the next read reports the end.
		return read, nil
	}

	return read, err //nolint:wrapcheck // io.EOF must stay bare.
}
