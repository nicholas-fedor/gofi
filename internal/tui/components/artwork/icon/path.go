// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package icon

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// point is a point of an outline.
type point struct {
	// x is how far right it is.
	x float32
	// y is how far down it is.
	y float32
}

// pathReader reads SVG path data one token at a time.
type pathReader struct {
	// data is the path data.
	data string
	// at is where the next token starts.
	at int
}

// tracer collects the contours that the path data draws.
type tracer struct {
	// contours are the contours closed so far.
	contours [][]point
	// contour is the contour being drawn.
	contour []point
	// pen is where the pen is.
	pen point
	// start is where the contour being drawn started.
	start point
}

// Path data limits.
const (
	// minContour is the fewest points a contour encloses an area with.
	minContour = 3
	// contourPoints is the room a contour starts with, enough for most of the outlines.
	contourPoints = 16
	// curveLines is how many straight lines draw a curve.
	curveLines = 16
)

// errBadPath is returned for path data that holds a command the outlines do not use, or a command
// without its numbers.
var errBadPath = errors.New("unreadable path data")

// toward returns the point part of the way to another.
//
// Parameters:
//   - to: the other point.
//   - share: how much of the way, from 0 to 1.
//
// Returns:
//   - point: the point.
func (p point) toward(to point, share float32) point {
	return point{x: p.x + (to.x-p.x)*share, y: p.y + (to.y-p.y)*share}
}

// parse reads SVG path data. It reads the move, line, horizontal, vertical, and close commands in
// their absolute and relative forms, and the absolute cubic curve, which it draws as 16 lines. The
// numbers of a repeated command may follow without its letter.
//
// Parameters:
//   - data: the path data.
//
// Returns:
//   - [][]point: the closed contours, each from its first point.
//   - error: an error for a command the outlines do not use, or a command without its numbers.
func parse(data string) ([][]point, error) {
	reader := pathReader{data: data, at: 0}
	trace := tracer{contours: nil, contour: nil, pen: point{x: 0, y: 0}, start: point{x: 0, y: 0}}

	var command byte

	for {
		next, ok := reader.command()

		switch {
		case ok:
			command = next
		case reader.done():
			trace.close()

			return trace.contours, nil
		case command == 0:
			return nil, fmt.Errorf("%w: numbers before any command", errBadPath)
		default:
			// More numbers repeat the command before them.
		}

		var err error

		command, err = trace.apply(&reader, command)
		if err != nil {
			return nil, err
		}
	}
}

// apply carries out one command, reading its numbers.
//
// Parameters:
//   - reader: the path data, at the command's numbers.
//   - command: the command letter.
//
// Returns:
//   - byte: the command more numbers repeat, which is a line after a move, none after a close, and
//     the command itself otherwise.
//   - error: an error for a command the outlines do not use, or a command without its numbers.
func (t *tracer) apply(reader *pathReader, command byte) (byte, error) {
	if command == 'Z' || command == 'z' {
		t.close()

		return 0, nil
	}

	if command == 'C' {
		return command, t.curve(reader)
	}

	to, err := reader.step(command, t.pen)
	if err != nil {
		return 0, err
	}

	if command == 'M' || command == 'm' {
		t.move(to)

		// The numbers that follow a move are lines.
		return lineAfter(command), nil
	}

	t.line(to)

	return command, nil
}

// lineAfter returns the line command that repeats a move command, in the same form.
//
// Parameters:
//   - move: M or m.
//
// Returns:
//   - byte: L or l.
func lineAfter(move byte) byte {
	if move == 'm' {
		return 'l'
	}

	return 'L'
}

// close ends the contour being drawn, keeps it when it encloses an area, and returns the pen to
// where the contour started.
func (t *tracer) close() {
	if len(t.contour) >= minContour {
		t.contours = append(t.contours, t.contour)
	}

	t.contour, t.pen = nil, t.start
}

// curve extends the contour along a cubic Bézier curve, reading its two control points and its end.
//
// Parameters:
//   - reader: the path data, at the curve's numbers.
//
// Returns:
//   - error: an error when the numbers are missing.
func (t *tracer) curve(reader *pathReader) error {
	from := t.pen

	var controls [3]point

	for i := range controls {
		at, err := reader.pair(point{x: 0, y: 0})
		if err != nil {
			return err
		}

		controls[i] = at
	}

	for i := range curveLines {
		along := float32(i+1) / curveLines

		// Each round takes the points between neighbors, until one point of the curve is left.
		first, second, third := from.toward(controls[0], along), controls[0].toward(controls[1], along),
			controls[1].toward(controls[2], along)

		first, second = first.toward(second, along), second.toward(third, along)

		t.line(first.toward(second, along))
	}

	return nil
}

// line extends the contour straight to a point.
//
// Parameters:
//   - to: the point.
func (t *tracer) line(to point) {
	t.contour = append(t.contour, to)
	t.pen = to
}

// move ends the contour being drawn and starts one at a point.
//
// Parameters:
//   - to: the point.
func (t *tracer) move(to point) {
	t.close()

	t.contour = append(make([]point, 0, contourPoints), to)
	t.pen, t.start = to, to
}

// command reads a command letter, when one comes next.
//
// Returns:
//   - byte: the letter.
//   - bool: whether a letter came next.
func (r *pathReader) command() (byte, bool) {
	r.skip()

	if r.done() || !strings.ContainsRune("MmLlHhVvCZz", rune(r.data[r.at])) {
		return 0, false
	}

	letter := r.data[r.at]
	r.at++

	return letter, true
}

// done reports whether nothing but separators remains.
//
// Returns:
//   - bool: whether the data ends.
func (r *pathReader) done() bool {
	r.skip()

	return r.at >= len(r.data)
}

// number reads one number, such as 10.59, -1.41, or .33.
//
// Returns:
//   - float32: the number.
//   - error: an error when no number comes next.
func (r *pathReader) number() (float32, error) {
	r.skip()

	start := r.at
	if r.at < len(r.data) && (r.data[r.at] == '-' || r.data[r.at] == '+') {
		r.at++
	}

	dot := false

	for r.at < len(r.data) {
		c := r.data[r.at]
		if c == '.' && !dot {
			dot = true
		} else if c < '0' || c > '9' {
			break
		}

		r.at++
	}

	value, err := strconv.ParseFloat(r.data[start:r.at], 32)
	if err != nil {
		return 0, fmt.Errorf("%w: a number at %d", errBadPath, start)
	}

	return float32(value), nil
}

// pair reads the two numbers of a point, counted from an origin.
//
// Parameters:
//   - origin: the pen for a relative command, or the outline's corner.
//
// Returns:
//   - point: the point.
//   - error: an error when the numbers are missing.
func (r *pathReader) pair(origin point) (point, error) {
	across, err := r.number()
	if err != nil {
		return point{}, err
	}

	down, err := r.number()
	if err != nil {
		return point{}, err
	}

	return point{x: origin.x + across, y: origin.y + down}, nil
}

// single reads the one number of a horizontal or vertical line, counted from an origin.
//
// Parameters:
//   - origin: the pen's coordinate along the line for a relative command, or 0.
//
// Returns:
//   - float32: where the line ends along it.
//   - error: an error when the number is missing.
func (r *pathReader) single(origin float32) (float32, error) {
	value, err := r.number()
	if err != nil {
		return 0, err
	}

	return origin + value, nil
}

// skip passes the spaces and commas between tokens.
func (r *pathReader) skip() {
	for r.at < len(r.data) && (r.data[r.at] == ' ' || r.data[r.at] == ',') {
		r.at++
	}
}

// step reads the numbers of one command and returns where they move the pen.
//
// Parameters:
//   - command: the command letter.
//   - pen: where the pen is.
//
// Returns:
//   - point: where the pen moves to.
//   - error: an error for a command the outlines do not use, or missing numbers.
func (r *pathReader) step(command byte, pen point) (point, error) {
	// A relative command counts from the pen, and an absolute one from the outline's corner.
	origin := point{x: 0, y: 0}
	if command >= 'a' {
		origin = pen
	}

	switch command {
	case 'M', 'm', 'L', 'l':
		return r.pair(origin)
	case 'H', 'h':
		across, err := r.single(origin.x)

		return point{x: across, y: pen.y}, err
	case 'V', 'v':
		down, err := r.single(origin.y)

		return point{x: pen.x, y: down}, err
	default:
		return point{}, fmt.Errorf("%w: command %q", errBadPath, command)
	}
}
