// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"encoding/json"
	"errors"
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
	// Params holds what the notification carries.
	Params any `json:"params"`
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

// stationParams names a radio station.
type stationParams struct {
	// Name is the station name.
	Name string `json:"name"`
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

// decode parses one request.
//
// Parameters:
//   - line: the raw message.
//
// Returns:
//   - request: the request.
//   - *response: the parse error response, or nil when the message is valid.
func decode(line []byte) (request, *response) {
	var req request

	err := json.Unmarshal(line, &req)
	if err != nil {
		return request{}, failure(0, &Error{Message: "invalid message", Code: CodeParse})
	}

	return req, nil
}

// success builds a result response.
//
// Parameters:
//   - id: the request ID.
//   - result: the value to return, or nil.
//
// Returns:
//   - *response: the response.
func success(id int64, result any) *response {
	raw, err := json.Marshal(result)
	if err != nil {
		return failure(id, &Error{Message: "encode result", Code: CodeFailed})
	}

	return &response{Error: nil, JSONRPC: jsonrpcVersion, Result: raw, ID: id}
}

// failure builds an error response.
//
// Parameters:
//   - id: the request ID, or 0 when it is unknown.
//   - rpcErr: the error to return.
//
// Returns:
//   - *response: the response.
func failure(id int64, rpcErr *Error) *response {
	return &response{Error: rpcErr, JSONRPC: jsonrpcVersion, Result: nil, ID: id}
}

// errorOf turns a handler failure into its wire form.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - *Error: err itself when it is an [*Error], a CodeInvalidParams error with its message for a
//     [Refusal], or a CodeFailed error with its message.
func errorOf(err error) *Error {
	rpcErr, ok := errors.AsType[*Error](err)
	if ok {
		return rpcErr
	}

	if _, refused := errors.AsType[Refusal](err); refused {
		return &Error{Message: err.Error(), Code: CodeInvalidParams}
	}

	return &Error{Message: err.Error(), Code: CodeFailed}
}
