// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"github.com/nicholas-fedor/gofi/internal/ipc"
)

// seekParams moves the position.
type seekParams struct {
	// PositionMs is the target position in milliseconds.
	PositionMs int64 `json:"positionMs"`
}

// volumeParams sets the volume.
type volumeParams struct {
	// Volume is the gain from 0 to 1.
	Volume float64 `json:"volume"`
}

// repeatParams sets the repeat mode.
type repeatParams struct {
	// Mode is off, all, or one.
	Mode string `json:"mode"`
}

// shuffleParams turns shuffle on or off.
type shuffleParams struct {
	// On turns shuffle on.
	On bool `json:"on"`
}

// pathsParams names files and folders to play or queue.
type pathsParams struct {
	// Paths are the absolute paths of files and folders.
	Paths []string `json:"paths"`
}

// linksParams names links to play, such as YouTube videos and playlists.
type linksParams struct {
	// Links are the links, in order. They are public page links, never signed media URLs.
	Links []string `json:"links"`
}

// stationParams names a radio station.
type stationParams struct {
	// Name is the station name.
	Name string `json:"name"`
}

// idParams names a queue entry.
type idParams struct {
	// ID is the queue entry ID.
	ID uint64 `json:"id"`
}

// pageParams are the params of queue.list.
type pageParams struct {
	// Offset is the play order position of the first entry to return, from 0.
	Offset int `json:"offset"`
	// Limit is the most entries to return, from 1 to 1000.
	Limit int `json:"limit"`
}

// moveParams moves a queue entry in play order.
type moveParams struct {
	// ID is the queue entry ID.
	ID uint64 `json:"id"`
	// Offset is how many places to move the entry, negative to move it up.
	Offset int `json:"offset"`
}

// maxQueuePage is the most entries one queue.list call returns.
const maxQueuePage = 1000

// The transport methods.
var (
	// methodStatus returns the playback state.
	methodStatus = ipc.Method[ipc.None, Status]{Name: "status"}
	// methodToggle pauses or resumes.
	methodToggle = ipc.Method[ipc.None, ipc.None]{Name: "toggle"}
	// methodPause pauses.
	methodPause = ipc.Method[ipc.None, ipc.None]{Name: "pause"}
	// methodResume resumes, or starts the queue when stopped.
	methodResume = ipc.Method[ipc.None, ipc.None]{Name: "resume"}
	// methodStop stops and keeps the queue.
	methodStop = ipc.Method[ipc.None, ipc.None]{Name: "stop"}
	// methodNext skips to the next entry.
	methodNext = ipc.Method[ipc.None, ipc.None]{Name: "next"}
	// methodPrev restarts the entry or goes back one.
	methodPrev = ipc.Method[ipc.None, ipc.None]{Name: "prev"}
	// methodSeek moves the position.
	methodSeek = ipc.Method[seekParams, ipc.None]{Name: "seek"}
	// methodVolume sets the volume.
	methodVolume = ipc.Method[volumeParams, ipc.None]{Name: "volume"}
	// methodRepeat sets the repeat mode.
	methodRepeat = ipc.Method[repeatParams, ipc.None]{Name: "repeat"}
	// methodShuffle turns shuffle on or off.
	methodShuffle = ipc.Method[shuffleParams, ipc.None]{Name: "shuffle"}
	// methodSleep sets the sleep timer, or turns it off with the zero timer.
	methodSleep = ipc.Method[Sleep, ipc.None]{Name: "sleep"}
	// subscribeState turns the connection into a stream of state notifications.
	subscribeState = ipc.Subscription[Status]{Name: "subscribe", Note: "state"}
)

// The queue methods.
var (
	// methodPlay replaces the queue with files and plays it.
	methodPlay = ipc.Method[pathsParams, ipc.None]{Name: "play"}
	// methodPlayLinks replaces the queue with what links name, such as YouTube videos, and plays
	// it.
	methodPlayLinks = ipc.Method[linksParams, ipc.None]{Name: "play.links"}
	// methodRadioPlay replaces the queue with a radio station and plays it.
	methodRadioPlay = ipc.Method[stationParams, ipc.None]{Name: "radio.play"}
	// methodQueueAdd appends to the queue.
	methodQueueAdd = ipc.Method[pathsParams, ipc.None]{Name: "queue.add"}
	// methodQueueList returns one page of the queue.
	methodQueueList = ipc.Method[pageParams, QueuePage]{Name: "queue.list"}
	// methodQueueRemove deletes a queue entry.
	methodQueueRemove = ipc.Method[idParams, ipc.None]{Name: "queue.remove"}
	// methodQueueJump plays a queue entry.
	methodQueueJump = ipc.Method[idParams, ipc.None]{Name: "queue.jump"}
	// methodQueueMove moves a queue entry in play order.
	methodQueueMove = ipc.Method[moveParams, ipc.None]{Name: "queue.move"}
	// methodQueueClear removes every queue entry except the current one.
	methodQueueClear = ipc.Method[ipc.None, ipc.None]{Name: "queue.clear"}
	// methodQueueReshuffle shuffles the queue entries up next once.
	methodQueueReshuffle = ipc.Method[ipc.None, ipc.None]{Name: "queue.reshuffle"}
)
