// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package header

import (
	"bytes"
	"fmt"

	"github.com/nicholas-fedor/flac-decoder/metadata"
)

const (
	// flacMagic starts a FLAC stream.
	flacMagic = "fLaC"
	// flacStartSize is the size of the signature and then the STREAMINFO block, which is always the
	// first metadata block. Its header takes 4 bytes and its body 34.
	flacStartSize = len(flacMagic) + 4 + 34
)

// flac reads the STREAMINFO block of a FLAC stream.
//
// Parameters:
//   - off: the offset of the fLaC signature.
//
// Returns:
//   - Info: the codec, bit depth, sample rate, and length.
//   - error: [ErrUnrecognized], or the read failure.
func (s *source) flac(off int64) (Info, error) {
	start, err := s.read(off, flacStartSize)
	if err != nil {
		return Info{}, err
	}

	return flacInfo(start)
}

// flacInfo reads the STREAMINFO block at the start of a FLAC stream.
//
// Parameters:
//   - start: the start of the stream, from its signature.
//
// Returns:
//   - Info: the codec, bit depth, sample rate, and length.
//   - error: [ErrUnrecognized].
func flacInfo(start []byte) (Info, error) {
	// The start ends after STREAMINFO, and the read fails there with that block read.
	blocks, _ := metadata.Read( //nolint:errcheck // A block that does not read has no sample rate.
		bytes.NewReader(start), metadata.TypeStreamInfo,
	)
	info := blocks.StreamInfo

	if info.SampleRate == 0 {
		return Info{}, fmt.Errorf("%w: FLAC stream has no STREAMINFO with a sample rate", ErrUnrecognized)
	}

	return Info{
		Codec: codecFLAC, BitDepth: info.BitDepth, SampleRate: info.SampleRate, InputRate: 0, Samples: info.Samples,
	}, nil
}
