// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package check

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"slices"
)

// wavPeek reads the bytes of a WAV file at an offset, for its header to be checked.
type wavPeek func(off int64, size int) ([]byte, error)

// wavWalk is a walk over a WAV file's chunks.
type wavWalk struct {
	// peek reads the file's bytes.
	peek wavPeek
	// size is the file's size, or -1 for a stream of unknown size.
	size int64
	// off is where the next chunk starts.
	off int64
	// format reports whether the fmt chunk was read.
	format bool
}

// peekedStream is a stream whose first bytes were read to check its header. A read of it replays
// those bytes before the rest. Each read is filled whole, since the WAV decoder drops a frame a
// read cuts short.
type peekedStream struct {
	io.Closer

	// reader reads the bytes read ahead and then the rest of the stream.
	reader io.Reader
}

// Limits of a WAV header that the WAV decoder sizes its reads by.
const (
	// wavChunkMax is the most a chunk before the samples may declare, which the decoder reads whole
	// to skip it. Such chunks hold tags and cover art, which take far less.
	wavChunkMax = 64 << 20
	// wavStreamPeekMax is the most of a stream that cannot seek read ahead to find where its
	// samples start, which a WAV file puts within a few kilobytes.
	wavStreamPeekMax = 1 << 20
	// wavFmtMax is the most a fmt chunk may declare, which is 16, 18, or 40 bytes.
	wavFmtMax = 1024
	// wavMaxChunks is the most chunks read before the samples.
	wavMaxChunks = 64
	// wavRIFFSize is the size of the RIFF WAVE header before the first chunk.
	wavRIFFSize = 12
	// wavChunkHead is the size of a chunk's ID and 32-bit size.
	wavChunkHead = 8
	// wavFmtBody is the size of a plain fmt chunk.
	wavFmtBody = 16
	// wavChunkAlign is the alignment of chunks, which an odd-sized chunk is padded to.
	wavChunkAlign = 2
)

// Channels is how many channels every decoded stream gives, which is two, with a mono source on
// both.
const Channels = 2

// maxSampleRate is the highest sample rate a stream may declare. It is more than twice the 352.8
// kHz of DXD, past any audio. With this limit, a malformed header's rate never sizes a resampler.
const maxSampleRate = 768_000

// errBadWAV is wrapped by the failure of a WAV file whose header the decoder would read unsafely.
var errBadWAV = errors.New("malformed WAV header")

// wavSampleBits are the sample sizes the WAV decoder plays.
var wavSampleBits = []uint16{8, 16, 24}

// WAV checks a WAV file's header before the decoder reads it.
//
// The chunks before the samples must fit in the file and be small. The fmt chunk must describe
// samples the decoder plays. The decoder would read a chunk of any declared size whole, and divide
// by a block size of 0.
//
// A file is checked where it lies and read again from its start. A stream that cannot seek is read
// ahead up to its samples, and what was read is replayed.
//
// Parameters:
//   - src: the WAV file or stream.
//
// Returns:
//   - [io.ReadCloser]: the file or stream from its start, whose Close closes the source.
//   - error: the malformed header failure of a header the decoder would read unsafely, or the read
//     failure.
func WAV(src io.ReadCloser) (io.ReadCloser, error) {
	if seeker, ok := src.(io.ReadSeeker); ok {
		size, err := seeker.Seek(0, io.SeekEnd)
		if err != nil {
			return nil, fmt.Errorf("check WAV header: %w", err)
		}

		err = walkWAV(seekPeek(seeker), size)
		if err != nil {
			return nil, err
		}

		_, err = seeker.Seek(0, io.SeekStart)
		if err != nil {
			return nil, fmt.Errorf("check WAV header: %w", err)
		}

		return src, nil
	}

	var read []byte

	peek := func(off int64, size int) ([]byte, error) {
		end := off + int64(size)
		if end > wavStreamPeekMax {
			return nil, fmt.Errorf("%w: the samples start past the first %d bytes", errBadWAV, wavStreamPeekMax)
		}

		if more := int(end) - len(read); more > 0 {
			read = slices.Grow(read, more)

			got, err := io.ReadFull(src, read[len(read):int(end)])

			read = read[:len(read)+got]

			if err != nil {
				return nil, fmt.Errorf("check WAV header: %w", err)
			}
		}

		return read[off:end], nil
	}

	err := walkWAV(peek, -1)
	if err != nil {
		return nil, err
	}

	return peekedStream{Closer: src, reader: io.MultiReader(bytes.NewReader(read), src)}, nil
}

// Read fills the whole buffer, unless the stream ends first.
//
// Parameters:
//   - dst: where the bytes go.
//
// Returns:
//   - int: how many bytes were read.
//   - error: a bare [io.EOF] at the end, or the stream's failure.
func (p peekedStream) Read(dst []byte) (int, error) {
	read, err := io.ReadFull(p.reader, dst)
	if errors.Is(err, io.ErrUnexpectedEOF) {
		// The last bytes come now, and the next read reports the end.
		return read, nil
	}

	return read, err //nolint:wrapcheck // io.EOF must stay bare.
}

// seekPeek returns the peek of a file, which seeks to each offset.
//
// Parameters:
//   - seeker: the file.
//
// Returns:
//   - wavPeek: the peek.
func seekPeek(seeker io.ReadSeeker) wavPeek {
	return func(off int64, size int) ([]byte, error) {
		_, err := seeker.Seek(off, io.SeekStart)
		if err != nil {
			return nil, fmt.Errorf("check WAV header: %w", err)
		}

		buf := make([]byte, size) //nolint:makezero // Filled by io.ReadFull, not append.

		_, err = io.ReadFull(seeker, buf)
		if err != nil {
			return nil, fmt.Errorf("check WAV header: %w", err)
		}

		return buf, nil
	}
}

// walkWAV walks a WAV file's chunks up to its samples and checks each one before the decoder
// reads it.
//
// Parameters:
//   - peek: reads the file's bytes.
//   - size: the file's size, or -1 for a stream of unknown size.
//
// Returns:
//   - error: the malformed header failure of a header the decoder would read unsafely, or the read
//     failure.
func walkWAV(peek wavPeek, size int64) error {
	riff, err := peek(0, wavRIFFSize)
	if err != nil {
		return err
	}

	if string(riff[:4]) != "RIFF" || string(riff[8:]) != "WAVE" {
		return fmt.Errorf("%w: not a RIFF WAVE file", errBadWAV)
	}

	walk := wavWalk{peek: peek, size: size, off: wavRIFFSize, format: false}

	for range wavMaxChunks {
		done, err := walk.next()
		if done || err != nil {
			return err
		}
	}

	return fmt.Errorf("%w: no samples in the first %d chunks", errBadWAV, wavMaxChunks)
}

// check checks a chunk before the samples, which must fit in the file. A fmt chunk's size and body
// are checked, and any other chunk may declare at most 64 MiB.
//
// Parameters:
//   - id: the chunk's ID.
//   - length: the size it declares.
//
// Returns:
//   - error: the malformed header failure of a header the decoder would read unsafely, or the read
//     failure.
func (w *wavWalk) check(id string, length int64) error {
	switch {
	case w.size >= 0 && w.off+wavChunkHead+length > w.size:
		return fmt.Errorf("%w: the %q chunk runs past the end of the file", errBadWAV, id)
	case id == "fmt ":
		if length < wavFmtBody || length > wavFmtMax {
			return fmt.Errorf("%w: the fmt chunk declares %d bytes", errBadWAV, length)
		}

		err := checkWAVFormat(w.peek, w.off+wavChunkHead)

		w.format = err == nil

		return err
	case length > wavChunkMax:
		return fmt.Errorf("%w: the %q chunk declares %d bytes", errBadWAV, id, length)
	default:
		return nil
	}
}

// next checks the chunk at the walk's offset and moves past it.
//
// Returns:
//   - bool: whether the chunk starts the samples.
//   - error: the malformed header failure of a header the decoder would read unsafely, or the read
//     failure.
func (w *wavWalk) next() (bool, error) {
	head, err := w.peek(w.off, wavChunkHead)
	if err != nil {
		return false, err
	}

	id, length := string(head[:4]), int64(binary.LittleEndian.Uint32(head[4:]))

	if id == "data" {
		if !w.format {
			return false, fmt.Errorf("%w: the samples come before the fmt chunk", errBadWAV)
		}

		return true, nil
	}

	err = w.check(id, length)

	w.off += wavChunkHead + length + length%wavChunkAlign

	return false, err
}

// checkWAVFormat checks a fmt chunk's body. It must name channels, a sample rate, and a sample size
// the decoder plays. Its block must be large enough for the samples the decoder reads of a frame,
// one channel's or the first two's.
//
// Parameters:
//   - peek: reads the file's bytes.
//   - off: where the chunk's body starts.
//
// Returns:
//   - error: the malformed header failure of a header the decoder would read unsafely, or the read
//     failure.
func checkWAVFormat(peek wavPeek, off int64) error {
	body, err := peek(off, wavFmtBody)
	if err != nil {
		return err
	}

	channelCount := binary.LittleEndian.Uint16(body[2:])
	rate := binary.LittleEndian.Uint32(body[4:])
	block := binary.LittleEndian.Uint16(body[12:])
	bits := binary.LittleEndian.Uint16(body[14:])

	switch {
	case channelCount == 0:
		return fmt.Errorf("%w: no channels", errBadWAV)
	case !PlaysRate(int(rate)):
		return fmt.Errorf("%w: a sample rate of %d Hz", errBadWAV, rate)
	case !slices.Contains(wavSampleBits, bits):
		return fmt.Errorf("%w: %d-bit samples", errBadWAV, bits)
	case int(block) < int(min(channelCount, Channels))*int(bits)/8:
		return fmt.Errorf("%w: a block of %d bytes", errBadWAV, block)
	default:
		return nil
	}
}

// PlaysRate reports whether a stream's declared sample rate is one audio uses.
//
// Parameters:
//   - rate: the rate in Hz.
//
// Returns:
//   - bool: true from 1 Hz up to 768 kHz.
func PlaysRate(rate int) bool {
	return rate > 0 && rate <= maxSampleRate
}
