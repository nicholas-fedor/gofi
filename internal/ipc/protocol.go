// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"time"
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
	// Result is the return value, or is empty when there is none.
	Result json.RawMessage `json:"result,omitempty"`
	// ID is the ID of the request.
	ID int64 `json:"id"`
}

// notification is a message the server sends without a request.
type notification struct {
	// Params is the data sent with the notification.
	Params any `json:"params"`
	// JSONRPC is always "2.0".
	JSONRPC string `json:"jsonrpc"`
	// Method names the notification.
	Method string `json:"method"`
}

// streamNote is a notification a method sends ahead of its result, such as a scan's progress, or
// one that either side of an attached connection sends, encoding jsonrpc, method, and params in
// that order.
type streamNote struct {
	// JSONRPC is always "2.0".
	JSONRPC string `json:"jsonrpc"`
	// Method names the notification.
	Method string `json:"method"`
	// Params is the data sent with the notification, encoded. It is empty for a notification
	// without data, which leaves params out.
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
	// HostsTerminals reports whether the server runs a TUI on the terminals that attach. A gofi
	// that runs its own TUI hosts none.
	HostsTerminals bool `json:"hostsTerminals"`
}

// Protocol limits and version.
const (
	// protoVersion is the protocol version this build speaks. A client and a server of other
	// versions refuse each other, so each change to the methods or their params takes a new one.
	protoVersion = 17
	// jsonrpcVersion is the JSON-RPC version given in every message.
	jsonrpcVersion = "2.0"
	// maxMessage is the longest message either side accepts, in bytes, with room for the paths of
	// every file of a large library, which play and queue.add carry.
	maxMessage = 32 << 20
	// unparsedID is the ID of the server's answer to a message it could not parse, whose own ID it
	// cannot read. No request takes it, since a client numbers its requests from 1.
	unparsedID = 0
)

// Error codes.
const (
	// codeParse means the message was not valid JSON.
	codeParse = -32700
	// codeMethodNotFound means the server has no such method.
	codeMethodNotFound = -32601
	// CodeInvalidParams means the arguments were missing or wrong.
	CodeInvalidParams = -32602
	// codeFailed means the call was valid but failed.
	codeFailed = 1
	// codeProtocol means the connection skipped the hello or speaks another version.
	codeProtocol = 2
	// codeFull means the server has too many connections to serve another.
	codeFull = 3
)

// Method names.
const (
	// methodHello opens a connection.
	methodHello = "hello"
	// methodAttach hands the connection to the server's takeover, which gofi serve runs the TUI on
	// the caller's terminal.
	methodAttach = "attach"
	// methodQuit stops gofi serve.
	methodQuit = "quit"
)

// Connection timeouts.
const (
	// helloTimeout closes a connection that sends no hello for this long. It is short, since a
	// client says hello as it connects, and one that does not takes the place of another.
	helloTimeout = 5 * time.Second
	// idleTimeout closes a greeted connection that sends nothing for this long.
	idleTimeout = time.Minute
	// writeTimeout bounds writing one response.
	writeTimeout = 5 * time.Second
)

// errHangup is returned when the client closes the connection while its next message is awaited.
var errHangup = errors.New("client hung up")

// Error returns the message. The code is for programs, so it is left out.
//
// Returns:
//   - string: the error text.
func (e *Error) Error() string {
	return e.Message
}

// Is reports whether target is [ErrFull] and the server refused the connection for it.
//
// Parameters:
//   - target: the error to match.
//
// Returns:
//   - bool: whether e matches target.
func (e *Error) Is(target error) bool {
	return e.Code == codeFull && target == ErrFull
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
		return request{}, failure(unparsedID, &Error{Message: "invalid message", Code: codeParse})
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
		return failure(id, &Error{Message: "encode result", Code: codeFailed})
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

// newNote frames a notification that a stream method or one side of an attached connection sends.
//
// Parameters:
//   - method: the notification's name.
//   - params: the data to send with it, or nil for none.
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
//     refusal, or an error of code 1 with its message.
func errorOf(err error) *Error {
	rpcErr, ok := errors.AsType[*Error](err)
	if ok {
		return rpcErr
	}

	if _, refused := errors.AsType[refuser](err); refused {
		return &Error{Message: err.Error(), Code: CodeInvalidParams}
	}

	return &Error{Message: err.Error(), Code: codeFailed}
}

// readLine waits for the next message.
//
// Parameters:
//   - conn: the connection, whose read deadline is set.
//   - lines: the scanner reading conn.
//   - timeout: how long to wait.
//
// Returns:
//   - []byte: the message, which is valid until the next read.
//   - error: the deadline or read failure, or a hang-up failure when the client closed.
func readLine(conn net.Conn, lines *bufio.Scanner, timeout time.Duration) ([]byte, error) {
	err := conn.SetReadDeadline(time.Now().Add(timeout))
	if err != nil {
		return nil, fmt.Errorf("set read deadline: %w", err)
	}

	if !lines.Scan() {
		err = lines.Err()
		if err == nil {
			return nil, errHangup
		}

		return nil, fmt.Errorf("read message: %w", err)
	}

	return lines.Bytes(), nil
}

// writeLine sends one response or notification within 5 seconds.
//
// Parameters:
//   - conn: the connection, whose write deadline is set.
//   - out: the encoder writing to conn.
//   - msg: the response or notification.
//
// Returns:
//   - error: the deadline or write failure.
func writeLine(conn net.Conn, out *json.Encoder, msg any) error {
	err := conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	if err != nil {
		return fmt.Errorf("set write deadline: %w", err)
	}

	err = out.Encode(msg)
	if err != nil {
		return fmt.Errorf("write message: %w", err)
	}

	return nil
}
