// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"math"
	"math/bits"
	"time"
)

// FrameTime returns how long a count of frames lasts at a rate.
//
// It is rounded down to a nanosecond. A frame is one tick of a clock that runs at the rate, such as
// a frame of audio or a unit of a container's timescale.
//
// The product is worked out in 128 bits. It fits any count whose time is below the longest
// [time.Duration], about 292 years. FrameTime allocates nothing, so the audio engine can call it
// while it streams.
//
// Parameters:
//   - frames: how many frames.
//   - rate: the frames in a second.
//
// Returns:
//   - [time.Duration]: the time, the longest Duration when it does not fit, or 0 for a negative
//     count or a rate below 1.
//   - bool: whether the time fits, with the count not negative and the rate above 0.
func FrameTime(frames int64, rate int) (time.Duration, bool) {
	if frames < 0 || rate < 1 {
		return 0, false
	}

	quo, ok := mulDiv(uint64(frames), uint64(time.Second), uint64(rate))
	if !ok || quo > math.MaxInt64 {
		return math.MaxInt64, false
	}

	return time.Duration(quo), true
}

// SecondsTime returns how long a count of seconds lasts.
//
// It is rounded down to a nanosecond. The count may have a fraction, such as a length of 3723.5
// that a feed or a server writes. A float that does not fit an int64 converts to a value the Go
// spec leaves to the platform. SecondsTime bounds the count first, so it gives the same answer
// everywhere, and allocates nothing.
//
// Parameters:
//   - seconds: the count of seconds.
//
// Returns:
//   - [time.Duration]: the time, the longest Duration when it does not fit, or 0 for a negative
//     count or NaN.
//   - bool: whether the time fits, with the count neither negative nor NaN.
func SecondsTime(seconds float64) (time.Duration, bool) {
	nanos := seconds * float64(time.Second)

	switch {
	case !(nanos >= 0):
		// The comparison is false for NaN too.
		return 0, false
	case nanos >= float64(math.MaxInt64):
		// The largest int64 rounds up to 2^63 as a float, which no int64 holds, while every float
		// below it fits.
		return math.MaxInt64, false
	default:
		return time.Duration(nanos), true
	}
}

// FrameCount returns how many whole frames at a rate fit in a span of time, rounded down. The
// product is worked out in 128 bits, so it cannot wrap. FrameCount allocates nothing, so the audio
// engine can call it while it streams.
//
// Parameters:
//   - span: the time.
//   - rate: the frames in a second.
//
// Returns:
//   - int: the frames, the largest int when they do not fit one, or 0 for a negative span or a
//     rate below 1.
func FrameCount(span time.Duration, rate int) int {
	if span < 0 || rate < 1 {
		return 0
	}

	quo, ok := mulDiv(uint64(span), uint64(rate), uint64(time.Second))
	if !ok || quo > math.MaxInt {
		return math.MaxInt
	}

	return int(quo)
}

// mulDiv returns a*b/divisor. It is rounded down with the product worked out in 128 bits.
//
// Parameters:
//   - a: the first factor.
//   - b: the second factor.
//   - divisor: the divisor, above 0.
//
// Returns:
//   - uint64: the quotient.
//   - bool: whether the quotient fits 64 bits.
func mulDiv(a, b, divisor uint64) (uint64, bool) {
	hi, lo := bits.Mul64(a, b)
	if hi >= divisor {
		// The quotient would not fit 64 bits, and Div64 panics on it.
		return 0, false
	}

	quo, _ := bits.Div64(hi, lo, divisor)

	return quo, true
}
