// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remotecli

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Parsing limits.
const (
	// percent converts between a percentage and a gain.
	percent = 100
	// clockParts is the most colon-separated parts a clock position has: hours, minutes, seconds.
	clockParts = 3
	// clockBase is the number of seconds in a minute and minutes in an hour.
	clockBase = 60
)

var (
	// ErrBadPosition is returned for a seek position that does not parse.
	ErrBadPosition = errors.New("position must look like 1:30, 90, 1m30s, +10s or -0:15")
	// ErrBadVolume is returned for a volume that does not parse.
	ErrBadVolume = errors.New("volume must be a percentage such as 70, +5 or -10")
	// ErrBadID is returned for a queue entry ID that does not parse.
	ErrBadID = errors.New("queue entry ID must be a positive number")
	// ErrBadOffset is returned for a move offset that does not parse.
	ErrBadOffset = errors.New("offset must be a whole number such as 2 or -1")
)

// ParseSeek returns the target of a seek argument. A leading + or - moves relative to the
// current position.
//
// Parameters:
//   - arg: the position, as m:ss, h:mm:ss, a Go duration or whole seconds.
//   - current: the current position, for relative seeks.
//
// Returns:
//   - [time.Duration]: the target, never below zero.
//   - error: [ErrBadPosition] when arg does not parse.
func ParseSeek(arg string, current time.Duration) (time.Duration, error) {
	sign, body := 0, arg

	switch {
	case strings.HasPrefix(arg, "+"):
		sign, body = 1, arg[1:]
	case strings.HasPrefix(arg, "-"):
		sign, body = -1, arg[1:]
	default:
		// An absolute position.
	}

	offset, err := parsePosition(body)
	if err != nil {
		return 0, fmt.Errorf("%w: %q", ErrBadPosition, arg)
	}

	if sign == 0 {
		return offset, nil
	}

	return max(current+time.Duration(sign)*offset, 0), nil
}

// ParseVolume returns the gain a volume argument asks for. A leading + or - changes the
// current volume by that many percent.
//
// Parameters:
//   - arg: the percentage, optionally followed by %.
//   - current: the current gain, for relative changes.
//
// Returns:
//   - float64: the gain from 0 to 1.
//   - error: [ErrBadVolume] when arg does not parse.
func ParseVolume(arg string, current float64) (float64, error) {
	body := strings.TrimSuffix(arg, "%")
	relative := strings.HasPrefix(body, "+") || strings.HasPrefix(body, "-")

	value, err := strconv.ParseFloat(body, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: %q", ErrBadVolume, arg)
	}

	target := value / percent
	if relative {
		target += current
	}

	return min(max(target, 0), 1), nil
}

// ParseID returns the queue entry ID an argument names.
//
// Parameters:
//   - arg: the ID as listed by gofi queue.
//
// Returns:
//   - uint64: the ID.
//   - error: [ErrBadID] when arg is not a positive number.
func ParseID(arg string) (uint64, error) {
	id, err := strconv.ParseUint(arg, 10, 64)
	if err != nil || id == 0 {
		return 0, fmt.Errorf("%w: %q", ErrBadID, arg)
	}

	return id, nil
}

// ParseOffset returns how many places a move argument asks for.
//
// Parameters:
//   - arg: a whole number such as 2, +2 or -1. A negative offset moves up.
//
// Returns:
//   - int: the offset.
//   - error: [ErrBadOffset] when arg is not a whole number.
func ParseOffset(arg string) (int, error) {
	offset, err := strconv.Atoi(arg)
	if err != nil {
		return 0, fmt.Errorf("%w: %q", ErrBadOffset, arg)
	}

	return offset, nil
}

// parsePosition parses an unsigned position.
//
// Parameters:
//   - body: m:ss, h:mm:ss, a Go duration or whole seconds.
//
// Returns:
//   - [time.Duration]: the position.
//   - error: the parse failure.
func parsePosition(body string) (time.Duration, error) {
	seconds, err := strconv.ParseUint(body, 10, 32)
	if err == nil {
		return time.Duration(seconds) * time.Second, nil
	}

	if strings.Contains(body, ":") {
		return parseClock(body)
	}

	pos, err := time.ParseDuration(body)
	if err != nil || pos < 0 {
		return 0, ErrBadPosition
	}

	return pos, nil
}

// parseClock parses a clock position.
//
// Parameters:
//   - body: m:ss or h:mm:ss.
//
// Returns:
//   - [time.Duration]: the position.
//   - error: [ErrBadPosition] when body does not parse.
func parseClock(body string) (time.Duration, error) {
	parts := strings.Split(body, ":")
	if len(parts) > clockParts {
		return 0, ErrBadPosition
	}

	total := 0

	for i, part := range parts {
		value, err := strconv.Atoi(part)
		if err != nil || value < 0 || (i > 0 && value >= clockBase) {
			return 0, ErrBadPosition
		}

		total = total*clockBase + value
	}

	return time.Duration(total) * time.Second, nil
}
