// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

// isLive reports whether a queue entry plays a live stream.
//
// Parameters:
//   - id: the entry.
//
// Returns:
//   - bool: whether the entry is queued and its item is live.
func (c *Controller) isLive(id uint64) bool {
	entry, ok := c.queue.Entry(id)

	return ok && c.opener.Live(&entry.Item)
}

// released reports whether the current entry is a paused live stream, which holds no connection
// until Resume connects it again.
//
// Returns:
//   - bool: whether the entry is paused and live, with nothing of it opening or being heard.
func (c *Controller) released() bool {
	return c.state.Status == StatusPaused && c.jobs.Loading() == nil && c.isLive(c.state.Current) &&
		c.engine.Position(c.sink.Buffered()).Track == nil
}
