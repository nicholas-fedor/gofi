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

// takeLocked moves the oldest frames of the buffer into dst, once the stream plays them. The
// stream starts playing once the buffer holds enough to play on without a gap, or once no more
// is coming soon, because the connection ended. It stops when the buffer runs dry, so it fills
// again before the next frames play. The first frames after each start fade in.
//
// Parameters:
//   - dst: where the frames go.
//
// Returns:
//   - int: how many frames were moved.
func (l *Live) takeLocked(dst [][2]float64) int {
	if !l.playing && (l.size >= l.fill || l.ended || l.reconnecting.Load()) {
		l.playing, l.faded = true, 0
	}

	if !l.playing {
		return 0
	}

	taken := min(len(dst), l.size)

	for i := range taken {
		frame := l.ring[(l.head+i)%len(l.ring)]

		if l.faded < l.fade {
			l.faded++

			gain := float64(l.faded) / float64(l.fade)

			frame = [2]float64{frame[0] * gain, frame[1] * gain}
		}

		dst[i] = frame
	}

	l.head = (l.head + taken) % len(l.ring)

	l.size -= taken

	if taken < len(dst) {
		l.playing = false
	}

	return taken
}
