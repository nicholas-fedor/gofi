// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"github.com/gopxl/beep/v2"
)

// resampler converts a stream from one sample rate to another by Lagrange interpolation over a
// window of points around each frame it makes, as [beep.Resample] does. The weights of the
// points depend only on where the frame falls, so they are worked out once a frame for both
// channels, from running products rather than one product a point, and the points are whole
// frames apart, so their denominators are known ahead. It allocates nothing as it streams.
type resampler struct {
	// src is the stream at its own rate.
	src beep.Streamer
	// prev holds the block of src before cur, which a window may reach back into.
	prev [][2]float64
	// cur holds the latest block of src.
	cur [][2]float64
	// dist holds each point's distance from where the frame falls.
	dist []float64
	// weights holds each point's weight.
	weights []float64
	// inverse holds, for each number of points a window can have, the inverse of each point's
	// denominator.
	inverse [][]float64
	// ratio is the source rate over the target rate.
	ratio float64
	// pos is the next frame to make, at the target rate.
	pos float64
	// off is where cur starts in src.
	off int
	// end is where src ended, or the most an int holds while it goes on.
	end int
}

// Resampler sizes.
const (
	// resampleBlock is how many frames the resampler reads from its source at a time.
	resampleBlock = 512
	// resampleWidth is how many points a window holds: resampleQuality each side of a frame.
	resampleWidth = 2 * resampleQuality
	// resampleBefore is how many points a window holds before the source frame at or before
	// where a frame falls.
	resampleBefore = resampleQuality - 1
	// resampleAfter is how many points a window holds after that source frame.
	resampleAfter = resampleQuality
)

// newResampler returns src converted from rate from to rate to, interpolating over
// [resampleQuality] points each side of each frame.
//
// Parameters:
//   - from: src's rate.
//   - to: the rate to convert to.
//   - src: the stream.
//
// Returns:
//   - *resampler: the converted stream.
func newResampler(from, to beep.SampleRate, src beep.Streamer) *resampler {
	inverse := make([][]float64, resampleWidth+1) //nolint:makezero // Filled by index, not append.
	for count := 1; count <= resampleWidth; count++ {
		inverse[count] = inverseDenominators(count)
	}

	return &resampler{
		src:     src,
		prev:    make([][2]float64, resampleBlock),
		cur:     make([][2]float64, resampleBlock),
		dist:    make([]float64, resampleWidth),
		weights: make([]float64, resampleWidth),
		inverse: inverse,
		ratio:   float64(from) / float64(to),
		pos:     0,
		off:     -resampleBlock,
		end:     int(^uint(0) >> 1),
	}
}

// inverseDenominators returns the inverse of the Lagrange denominator of each of count points
// one apart: for point j, the product of j-m over every other point m.
//
// Parameters:
//   - count: how many points.
//
// Returns:
//   - []float64: the inverses, by point.
func inverseDenominators(count int) []float64 {
	out := make([]float64, count) //nolint:makezero // Filled by index, not append.

	for point := range out {
		denominator := 1.0

		for other := range count {
			if other != point {
				denominator *= float64(point - other)
			}
		}

		out[point] = 1 / denominator
	}

	return out
}

// Err returns the source's failure.
//
// Returns:
//   - error: the failure, or nil.
func (r *resampler) Err() error {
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
func (r *resampler) Stream(samples [][2]float64) (int, bool) {
	for i := range samples {
		want := r.pos * r.ratio
		start := int(want) - resampleBefore
		end := int(want) + resampleAfter + 1

		for end > r.off+resampleBlock {
			r.fill()
		}

		if int(want) >= r.end {
			return i, i > 0
		}

		start, end = max(start, 0), min(end, r.end)

		weights := r.weigh(want, start, end)

		var left, right float64

		for k, weight := range weights {
			frame := r.frameAt(start + k)

			left += weight * frame[0]
			right += weight * frame[1]
		}

		samples[i] = [2]float64{left, right}
		r.pos++
	}

	return len(samples), true
}

// fill reads the source's next block, keeping the block before it.
func (r *resampler) fill() {
	read, _ := r.src.Stream(r.prev)
	if read < len(r.prev) {
		r.end = r.off + resampleBlock + read
	}

	r.prev, r.cur = r.cur, r.prev

	r.off += resampleBlock
}

// frameAt returns the source's frame at x, which lies in the block before cur or in cur.
//
// Parameters:
//   - x: the frame's position in the source.
//
// Returns:
//   - [2]float64: the frame.
func (r *resampler) frameAt(x int) [2]float64 {
	if x < r.off {
		return r.prev[x-r.off+resampleBlock]
	}

	return r.cur[x-r.off]
}

// weigh returns the Lagrange weight of each point from start up to end for a frame at want: the
// product of want's distances from every other point, over the point's denominator. The products
// come from one pass forward and one back.
//
// Parameters:
//   - want: where the frame falls in the source.
//   - start: the first point.
//   - end: the point after the last.
//
// Returns:
//   - []float64: the weights, by point.
func (r *resampler) weigh(want float64, start, end int) []float64 {
	count := end - start
	dist, weights := r.dist[:count], r.weights[:count]

	for m := range dist {
		dist[m] = want - float64(start+m)
	}

	product := 1.0

	for j := range weights {
		weights[j] = product

		product *= dist[j]
	}

	product = 1.0

	for j := count - 1; j >= 0; j-- {
		weights[j] *= product * r.inverse[count][j]
		product *= dist[j]
	}

	return weights
}
