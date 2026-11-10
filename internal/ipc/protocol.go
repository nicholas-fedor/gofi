// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"encoding/json"
	"errors"
	"fmt"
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

// streamNote is a notification a method sends ahead of its result, such as a scan's progress,
// or one that either side of an attached connection sends. It encodes jsonrpc, method and params
// in that order.
type streamNote struct {
	// JSONRPC is always "2.0".
	JSONRPC string `json:"jsonrpc"`
	// Method names the notification.
	Method string `json:"method"`
	// Params holds what the notification carries, encoded, or is empty for a notification that
	// carries nothing, which leaves params out.
	Params json.RawMessage `json:"params,omitempty"`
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

// Protocol limits and version.
const (
	// ProtoVersion is the protocol version this build speaks. A client and a server of other
	// versions refuse each other, so each change to the methods or their params takes a new one.
	ProtoVersion = 17
	// jsonrpcVersion is the JSON-RPC version every message carries.
	jsonrpcVersion = "2.0"
	// maxMessage is the longest message either side accepts, in bytes: room for the paths of
	// every file of a large library, which play and queue.add carry.
	maxMessage = 32 << 20
	// unparsedID is the ID of the server's answer to a message it could not parse, whose own ID
	// it cannot read. No request takes it, since a client numbers its requests from 1.
	unparsedID = 0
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
	// methodAttach hands the connection to the server's takeover, which gofi serve runs the TUI
	// on the caller's terminal with.
	methodAttach = "attach"
	// methodQuit stops gofi serve.
	methodQuit = "quit"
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
		return request{}, failure(unparsedID, &Error{Message: "invalid message", Code: CodeParse})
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

// newNote frames a notification: one a stream method sends, or one either side of an attached
// connection sends.
//
// Parameters:
//   - method: the notification's name.
//   - params: what it carries, or nil for nothing.
//
// Returns:
//   - streamNote: the notification, without params when params is nil.
//   - error: the encode failure.
func newNote(method string, params any) (streamNote, error) {
	note := streamNote{JSONRPC: jsonrpcVersion, Method: method, Params: nil}

	if params == nil {
		return note, nil
	}

	encoded, err := json.Marshal(params)
	if err != nil {
		return streamNote{}, fmt.Errorf("encode %s: %w", method, err)
	}

	note.Params = encoded

	return note, nil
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
