// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import "context"

// push appends frames to the buffer. The caller made room for them.
//
// Parameters:
//   - frames: the decoded frames.
func (l *Live) push(frames [][2]float64) {
	l.mu.Lock()
	defer l.mu.Unlock()

	for _, frame := range frames {
		l.ring[(l.head+l.size)%len(l.ring)] = frame
		l.size++
	}
}

// room waits until the buffer has room, and returns how many frames fit.
//
// Parameters:
//   - ctx: ends the wait.
//
// Returns:
//   - int: the room in frames, or 0 when ctx ended first.
func (l *Live) room(ctx context.Context) int {
	for {
		l.mu.Lock()

		free := len(l.ring) - l.size
		l.mu.Unlock()

		if ctx.Err() != nil {
			return 0
		}

		if free > 0 {
			return free
		}

		select {
		case <-l.space:
		case <-ctx.Done():
			return 0
		}
	}
}

// takeLocked moves the oldest frames of the buffer into dst.
//
// Parameters:
//   - dst: where the frames go.
//
// Returns:
//   - int: how many frames were moved.
func (l *Live) takeLocked(dst [][2]float64) int {
	taken := min(len(dst), l.size)

	for i := range taken {
		dst[i] = l.ring[(l.head+i)%len(l.ring)]
	}

	l.head = (l.head + taken) % len(l.ring)

	l.size -= taken

	return taken
}
