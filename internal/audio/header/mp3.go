// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package header

import (
	"fmt"

	"github.com/nicholas-fedor/mp3-decoder/container"
	"github.com/nicholas-fedor/mp3-decoder/frame"
)

// mpegWindow is how much of the file is searched for the first frame.
//
// Encoders put the first frame right after the ID3v2 tag, but some leave a little junk before it.
const mpegWindow = 4 << 10

// mpeg finds the first MPEG audio frame in the window after off, and reads the stream's codec and
// length from it.
//
// A frame counts only when the frame after it starts where its size says, since audio data often
// holds the sync word by chance. A frame that starts the window and that the window ends before
// confirming is taken alone, as the whole of a short file. The codec follows the frame's layer.
//
// Parameters:
//   - off: the offset of the audio stream, past any ID3v2 tag.
//
// Returns:
//   - Info: the codec, the sample rate and the length a Xing, Info or VBRI tag gives.
//   - error: [ErrUnrecognized], or the read failure.
func (s *source) mpeg(off int64) (Info, error) {
	window, err := s.readUpTo(off, min(mpegWindow, s.left))
	if err != nil {
		return Info{}, err
	}

	at, first, ok := frame.Find(window, nil)
	if !ok && (at != 0 || first.Size() == 0) {
		return Info{}, fmt.Errorf("%w: no MPEG audio frame found", ErrUnrecognized)
	}

	var samples int64

	tag, ok := container.ParseInfo(first, window[at:min(at+first.Size(), len(window))])
	if ok {
		samples = tag.Samples(first)
	}

	return Info{
		Codec: mpegCodec(first.Layer), BitDepth: 0, SampleRate: first.SampleRate, InputRate: 0, Samples: samples,
	}, nil
}

// mpegCodec names the codec of an MPEG audio layer.
//
// Parameters:
//   - layer: the layer.
//
// Returns:
//   - string: MP1 for the first layer, MP2 for the second and MP3 for the third.
func mpegCodec(layer frame.Layer) string {
	switch layer {
	case frame.Layer1:
		return codecMP1
	case frame.Layer2:
		return codecMP2
	default:
		return codecMP3
	}
}
