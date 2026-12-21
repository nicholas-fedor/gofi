// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package resample

import (
	"math"

	"github.com/gopxl/beep/v2"
)

// Stream converts a stream from one sample rate to another through a band-limited filter.
//
// The filter is a sinc low-pass shaped by a Kaiser window, with its cutoff a little below half the
// lower of the two rates.
//
// Converting down, the filter removes what lies above the new rate's Nyquist frequency before it
// could fold back into the audible band, such as the ultrasonic noise of high resolution
// recordings. Converting up, it removes the images that would appear at the new rate.
//
// Each frame it makes weighs the source frames around where it falls, with the same weights for
// both channels.
//
// The weights come from a table of the filter, read between its entries. The stream is mirrored at
// its start and its end, so a track played gaplessly into the next keeps its level up to its last
// frame. It allocates nothing as it streams.
type Stream struct {
	// src is the stream at its own rate.
	src beep.Streamer
	// filter is the filter the frames are made with.
	filter *sincFilter
	// buf is two blocks of the source: the latest, and the one before it, which a window may extend
	// back into.
	buf [][2]float64
	// ratio is the source rate over the target rate.
	ratio float64
	// pos is the next frame to make, at the target rate.
	pos float64
	// block is how many frames of the source are in a block.
	block int
	// off is where the latest block starts in the source.
	off int
	// end is where the source ended, or the largest int while it goes on.
	end int
}

// sincFilter is the table of a windowed-sinc low-pass filter, which is the same either side of its
// center.
type sincFilter struct {
	// taps holds the filter at each step from its center outward, and zero past its reach.
	taps []float64
	// deltas holds the change from each tap to the next, which reads the filter between taps.
	deltas []float64
	// step is how many taps apart two source frames are in the table.
	step int
	// reach is how many source frames either side of a frame the filter weighs.
	reach int
}

// The design of the resampling filter.
const (
	// resampleCrossings is how many zero crossings of the sinc each side of its center the filter
	// keeps, at the lower rate, more of which make its cutoff steeper.
	resampleCrossings = 48
	// resampleRolloff is where the cutoff sits, as a share of half the lower rate. The filter keeps
	// the band up to 19.6 kHz flat at 44.1 kHz, and a leak past Nyquist folds back only above 21.8
	// kHz.
	resampleRolloff = 0.95
	// resampleBeta shapes the Kaiser window for about 90 dB of attenuation past the cutoff.
	resampleBeta = 9
	// resamplePhases is how many taps apart two zero crossings are in the table.
	resamplePhases = 512
	// resampleBlock is the fewest frames the resampler reads from its source at a time.
	resampleBlock = 512
	// resampleBlocks is how many blocks the buffer holds: the block before the latest, and the
	// latest.
	resampleBlocks = 2
	// resampleSpareTaps is how many zero taps the table holds past the filter's reach, for the read
	// between its last two taps.
	resampleSpareTaps = 2
)

// New returns a stream converted from one rate to another.
//
// Parameters:
//   - from: the stream's rate.
//   - to: the rate to convert to.
//   - src: the stream.
//
// Returns:
//   - *Stream: the converted stream.
func New(from, to beep.SampleRate, src beep.Streamer) *Stream {
	filter := newSincFilter(min(1, float64(to)/float64(from)))
	// A whole window fits in two blocks whichever way the blocks fall around it.
	block := max(resampleBlock, resampleBlocks*(filter.reach+1))

	return &Stream{
		src:    src,
		filter: filter,
		buf:    make([][2]float64, resampleBlocks*block),
		ratio:  float64(from) / float64(to),
		pos:    0,
		block:  block,
		off:    -block,
		end:    math.MaxInt,
	}
}

// newSincFilter returns the table of the filter for a conversion that keeps a share of the
// source's band.
//
// Parameters:
//   - scale: the lower rate over the source rate, or 1 when converting up.
//
// Returns:
//   - *sincFilter: the filter.
func newSincFilter(scale float64) *sincFilter {
	cutoff := scale * resampleRolloff
	span := resampleCrossings / scale
	step := max(1, int(math.Round(resamplePhases*scale)))
	reach := int(math.Ceil(span))
	taps := make([]float64, reach*step+resampleSpareTaps) //nolint:makezero // Filled by index, not append.
	norm := besselI0(resampleBeta)

	for i := range taps {
		dist := float64(i) / float64(step)
		if dist >= span {
			break
		}

		edge := dist / span

		taps[i] = cutoff * sinc(cutoff*dist) * besselI0(resampleBeta*math.Sqrt(1-edge*edge)) / norm
	}

	deltas := make([]float64, len(taps)) //nolint:makezero // Filled by index, not append.
	for i := range len(taps) - 1 {
		deltas[i] = taps[i+1] - taps[i]
	}

	return &sincFilter{taps: taps, deltas: deltas, step: step, reach: reach}
}

// sinc returns the normalized sinc function, sin(πx)/(πx).
//
// Parameters:
//   - x: the point.
//
// Returns:
//   - float64: the value, which is 1 at 0.
func sinc(x float64) float64 {
	if x == 0 {
		return 1
	}

	return math.Sin(math.Pi*x) / (math.Pi * x)
}

// besselI0 returns the modified Bessel function of the first kind of order zero, from its power
// series, for the Kaiser window.
//
// Parameters:
//   - x: the point.
//
// Returns:
//   - float64: the value.
func besselI0(x float64) float64 {
	// The series adds (x/2)^2k / (k!)^2 for each k, until a term no longer counts.
	const precision, quarter = 1e-12, 0.25

	sum, term, square := 1.0, 1.0, quarter*x*x

	for k := 1.0; term > precision*sum; k++ {
		term *= square / (k * k)

		sum += term
	}

	return sum
}

// Err returns the source's failure.
//
// Returns:
//   - error: the failure, or nil.
func (r *Stream) Err() error {
	return r.src.Err() //nolint:wrapcheck // The source's failure passes through as it is.
}

// Stream fills samples with frames at the target rate.
//
// Parameters:
//   - samples: where the frames go.
//
// Returns:
//   - int: how many frames were filled.
//   - bool: false once the source has ended and every frame from it was made.
func (r *Stream) Stream(samples [][2]float64) (int, bool) {
	for i := range samples {
		want := r.pos * r.ratio
		at := int(want)

		for at+r.filter.reach >= r.off+r.block {
			r.fill()
		}

		if at >= r.end {
			return i, i > 0
		}

		samples[i] = r.weigh(at, want-float64(at))
		r.pos++
	}

	return len(samples), true
}

// fill moves the latest block back and reads the next one from the source. Frames before the
// stream's start mirror its first frames, and frames past its end mirror its last.
func (r *Stream) fill() {
	copy(r.buf, r.buf[r.block:])

	cur := r.buf[r.block:]
	read := 0

	if r.end == math.MaxInt {
		read, _ = r.src.Stream(cur)
		if read < r.block {
			r.end = r.off + r.block + read
		}
	}

	r.off += r.block

	if r.off == 0 {
		r.mirrorStart(read)
	}

	for i := read; i < r.block; i++ {
		cur[i] = r.mirrored(r.off + i)
	}
}

// mirrorStart fills the block before the stream's first block with its first frames mirrored
// about the first one.
//
// Parameters:
//   - read: how many frames the first block holds.
func (r *Stream) mirrorStart(read int) {
	for i := 1; i <= r.block; i++ {
		frame := [2]float64{}
		if i < read {
			frame = r.buf[r.block+i]
		}

		r.buf[r.block-i] = frame
	}
}

// mirrored returns the frame at a place past the stream's end. That is the frame as far before the
// last one, or silence when that frame is not in the buffer.
//
// Parameters:
//   - x: the frame's place in the source, at or past the end.
//
// Returns:
//   - [2]float64: the frame.
func (r *Stream) mirrored(x int) [2]float64 {
	last := r.end - 1
	source := last - (x - last)
	at := source - r.off + r.block

	if source < 0 || at < 0 || at >= r.block+x-r.off {
		return [2]float64{}
	}

	return r.buf[at]
}

// weigh makes the frame that falls a fraction past a source frame. It is the sum of the frames
// around it, each weighted by the filter at its distance.
//
// Parameters:
//   - at: the source frame at or before where the frame falls, which is in the buffer with the
//     filter's reach either side.
//   - frac: how far past it the frame falls, from 0 up to 1.
//
// Returns:
//   - [2]float64: the frame.
func (r *Stream) weigh(at int, frac float64) [2]float64 {
	filter := r.filter
	center := at - r.off + r.block

	var left, right float64

	// The source frame lies the fraction before the frame, and each one before it lies 1 further.
	// Each is a whole number of steps along the table from the first, so the share between two taps
	// is the same for them all.
	place := frac * float64(filter.step)
	tap := int(place)
	share := place - float64(tap)

	for k := range filter.reach {
		weight := filter.taps[tap] + share*filter.deltas[tap]
		frame := r.buf[center-k]

		left += weight * frame[0]
		right += weight * frame[1]
		tap += filter.step
	}

	// The frames after it lie 1-frac, 2-frac, and so on after the frame.
	place = (1 - frac) * float64(filter.step)
	tap = int(place)
	share = place - float64(tap)

	for k := 1; k <= filter.reach; k++ {
		weight := filter.taps[tap] + share*filter.deltas[tap]
		frame := r.buf[center+k]

		left += weight * frame[0]
		right += weight * frame[1]
		tap += filter.step
	}

	return [2]float64{left, right}
}
