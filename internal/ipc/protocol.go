// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"encoding/json"
)

// Error is an error response from the server.
type Error struct {
	// Message describes the failure.
	Message string `json:"message"`
	// Code classifies the failure, using the JSON-RPC codes where they apply.
	Code int `json:"code"`
}

// request is one call from the client.
type request struct {
	// JSONRPC is always "2.0".
	JSONRPC string `json:"jsonrpc"`
	// Method names the call.
	Method string `json:"method"`
	// Params holds the arguments, or nothing.
	Params json.RawMessage `json:"params,omitempty"`
	// ID matches the response to the request.
	ID int64 `json:"id"`
}

// response is the server's answer to one request.
type response struct {
	// Error is set when the call failed.
	Error *Error `json:"error,omitempty"`
	// JSONRPC is always "2.0".
	JSONRPC string `json:"jsonrpc"`
	// Result holds the return value, or nothing.
	Result json.RawMessage `json:"result,omitempty"`
	// ID is the ID of the request.
	ID int64 `json:"id"`
}

// notification is a message the server sends without a request.
type notification struct {
	// Params holds the state.
	Params *Status `json:"params"`
	// JSONRPC is always "2.0".
	JSONRPC string `json:"jsonrpc"`
	// Method names the notification.
	Method string `json:"method"`
}

// helloParams opens a connection.
type helloParams struct {
	// Proto is the protocol version the client speaks.
	Proto int `json:"proto"`
}

// helloResult answers a hello.
type helloResult struct {
	// Proto is the protocol version the server speaks.
	Proto int `json:"proto"`
	// HostsTerminals reports whether the server runs a TUI on the terminals that attach, as gofi
	// serve does. A gofi that runs its own TUI hosts none.
	HostsTerminals bool `json:"hostsTerminals"`
}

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
	// Mode is off, all or one.
	Mode string `json:"mode"`
}

// shuffleParams turns shuffle on or off.
type shuffleParams struct {
	// On turns shuffle on.
	On bool `json:"on"`
}

// pathsParams names files to play or queue.
type pathsParams struct {
	// Paths are absolute file paths.
	Paths []string `json:"paths"`
	// Start is the index of the path to play first.
	Start int `json:"start"`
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
	// Limit is the most entries to return, from 1 to maxQueuePage.
	Limit int `json:"limit"`
}

// moveParams moves a queue entry in play order.
type moveParams struct {
	// ID is the queue entry ID.
	ID uint64 `json:"id"`
	// Offset is how many places to move the entry, negative to move it up.
	Offset int `json:"offset"`
}

// Protocol limits and version.
const (
	// ProtoVersion is the protocol version this build speaks. A client and a server of other
	// versions refuse each other, so each change to the methods or their params takes a new one.
	ProtoVersion = 13
	// jsonrpcVersion is the JSON-RPC version every message carries.
	jsonrpcVersion = "2.0"
	// maxMessage is the longest message either side accepts, in bytes: room for the paths of
	// every file of a large library, which play and queue.add carry.
	maxMessage = 32 << 20
	// maxQueuePage is the most entries one queue.list call returns.
	maxQueuePage = 1000
)

// Error codes.
const (
	// CodeParse means the message was not valid JSON.
	CodeParse = -32700
	// CodeMethodNotFound means the server has no such method.
	CodeMethodNotFound = -32601
	// CodeInvalidParams means the arguments were missing or wrong.
	CodeInvalidParams = -32602
	// CodeFailed means the call was valid but did not succeed.
	CodeFailed = 1
	// CodeProtocol means the connection skipped the hello or speaks another version.
	CodeProtocol = 2
)

// Method names.
const (
	// methodHello opens a connection.
	methodHello = "hello"
	// methodStatus returns the playback state.
	methodStatus = "status"
	// methodToggle pauses or resumes.
	methodToggle = "toggle"
	// methodPause pauses.
	methodPause = "pause"
	// methodResume resumes, or starts the queue when stopped.
	methodResume = "resume"
	// methodStop stops and keeps the queue.
	methodStop = "stop"
	// methodNext skips to the next entry.
	methodNext = "next"
	// methodPrev restarts the entry or goes back one.
	methodPrev = "prev"
	// methodSeek moves the position.
	methodSeek = "seek"
	// methodVolume sets the volume.
	methodVolume = "volume"
	// methodRepeat sets the repeat mode.
	methodRepeat = "repeat"
	// methodShuffle turns shuffle on or off.
	methodShuffle = "shuffle"
	// methodPlay replaces the queue and plays it.
	methodPlay = "play"
	// methodPlayLinks replaces the queue with what links name, such as YouTube videos, and
	// plays it.
	methodPlayLinks = "play.links"
	// methodQueueAdd appends to the queue.
	methodQueueAdd = "queue.add"
	// methodQueueList returns one page of the queue.
	methodQueueList = "queue.list"
	// methodQueueRemove deletes a queue entry.
	methodQueueRemove = "queue.remove"
	// methodQueueJump plays a queue entry.
	methodQueueJump = "queue.jump"
	// methodQueueMove moves a queue entry in play order.
	methodQueueMove = "queue.move"
	// methodQueueClear removes every queue entry except the current one.
	methodQueueClear = "queue.clear"
	// methodQueueReshuffle shuffles the queue entries up next once.
	methodQueueReshuffle = "queue.reshuffle"
	// methodRadioPlay replaces the queue with a radio station and plays it.
	methodRadioPlay = "radio.play"
	// methodConfigGet returns one setting.
	methodConfigGet = "config.get"
	// methodConfigList returns every setting.
	methodConfigList = "config.list"
	// methodConfigSet changes one setting.
	methodConfigSet = "config.set"
	// methodConfigReset restores one setting, or every setting, to its default.
	methodConfigReset = "config.reset"
	// methodConfigImport changes several settings at once.
	methodConfigImport = "config.import"
	// methodSourceSearch puts a source in search or leaves it out.
	methodSourceSearch = "source.search"
	// methodRadioAdd adds a radio station.
	methodRadioAdd = "radio.add"
	// methodRadioRemove removes a radio station.
	methodRadioRemove = "radio.remove"
	// methodRadioImport adds the stations of a playlist.
	methodRadioImport = "radio.import"
	// methodLibraryScan indexes the music folders, sending its progress before its result.
	methodLibraryScan = "library.scan"
	// methodLibraryProgress is the notification that carries a scan's progress.
	methodLibraryProgress = "library.progress"
	// methodSubscribe turns the connection into a stream of state notifications.
	methodSubscribe = "subscribe"
	// methodState is the notification that carries a new state.
	methodState = "state"
	// methodAttach hands the running gofi the caller's terminal, which then runs the TUI.
	methodAttach = "attach"
	// methodQuit stops gofi serve.
	methodQuit = "quit"
	// methodResize is the notification that carries an attached terminal's new size.
	methodResize = "resize"
	// methodReplaced is the notification that another terminal took the TUI over.
	methodReplaced = "replaced"
)

// Error returns the message. The code is for programs, so it is left out.
//
// Returns:
//   - string: the error text.
func (e *Error) Error() string {
	return e.Message
}
