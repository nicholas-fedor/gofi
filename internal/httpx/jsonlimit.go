// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpx

import (
	"errors"
	"io"
)

// jsonLimiter passes JSON through while it counts the objects and arrays it opens.
type jsonLimiter struct {
	// r is the JSON.
	r io.Reader
	// err is the failure of too many values once the limit was passed, which every later read
	// returns.
	err error
	// left is how many more objects and arrays may open.
	left int
	// inString reports whether the last byte read is inside a string.
	inString bool
	// escaped reports whether the last byte read is a backslash that escapes the next one.
	escaped bool
}

// errTooManyValues is returned by a reader [LimitJSON] returns once the JSON it passes on opens
// more objects and arrays than its limit.
var errTooManyValues = errors.New("response holds too many values")

// LimitJSON wraps a reader of JSON in one that fails once the JSON opens more objects and arrays
// than a limit.
//
// A byte limit alone leaves the decoded size free. A body of empty objects decodes each three bytes
// into a whole struct, so a server could make a small body fill the memory. Braces and brackets
// inside strings are not counted.
//
// Parameters:
//   - r: the JSON, already limited in bytes.
//   - maxValues: the most objects and arrays the JSON may open.
//
// Returns:
//   - [io.Reader]: the limited JSON.
func LimitJSON(r io.Reader, maxValues int) io.Reader {
	return &jsonLimiter{r: r, err: nil, left: maxValues, inString: false, escaped: false}
}

// Read reads JSON and counts what it opens.
//
// Parameters:
//   - buf: where the bytes go.
//
// Returns:
//   - int: how many bytes were passed on, which is every byte read unless the limit was passed.
//   - error: the read failure, [io.EOF] at the end, or the failure of too many values.
func (l *jsonLimiter) Read(buf []byte) (int, error) {
	if l.err != nil {
		return 0, l.err
	}

	read, err := l.r.Read(buf)

	if over := l.count(buf[:read]); over >= 0 {
		l.err = errTooManyValues

		return over, l.err
	}

	return read, err //nolint:wrapcheck // A reader returns io.EOF bare, and its source's errors as they are.
}

// count counts the objects and arrays that open in chunk, the next bytes of the JSON.
//
// Parameters:
//   - chunk: the bytes.
//
// Returns:
//   - int: the index of the byte that opens one past the limit, or -1 while within it.
func (l *jsonLimiter) count(chunk []byte) int {
	for i, char := range chunk {
		if l.inString {
			l.stringByte(char)

			continue
		}

		switch char {
		case '"':
			l.inString = true
		case '{', '[':
			l.left--
			if l.left < 0 {
				return i
			}
		default:
		}
	}

	return -1
}

// stringByte follows one byte inside a string, where a backslash escapes the byte after it and a
// quote that is not escaped ends the string.
//
// Parameters:
//   - char: the byte.
func (l *jsonLimiter) stringByte(char byte) {
	switch {
	case l.escaped:
		l.escaped = false
	case char == '\\':
		l.escaped = true
	case char == '"':
		l.inString = false
	default:
	}
}
