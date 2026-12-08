// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"encoding/json"
	"testing"
)

// FuzzDecode feeds arbitrary lines to the request decoder and the hello handshake, as any local
// client can send. The decoder refuses exactly the lines that are not a JSON request. Its
// refusal is a parse error response with ID 0. The handshake always returns a JSON-RPC 2.0
// response. It opens the connection only for a hello in this protocol version. It refuses
// everything else with an error that closes it.
//
// The seed corpus has a good hello, a hello in another version, a request before the hello, an
// empty object, a request with a huge ID, broken JSON and an empty line.
func FuzzDecode(f *testing.F) {
	for _, seed := range []string{
		`{"jsonrpc":"2.0","method":"hello","params":{"proto":17},"id":1}`,
		`{"jsonrpc":"2.0","method":"hello","params":{"proto":99},"id":2}`,
		`{"jsonrpc":"2.0","method":"status","id":3}`,
		`{}`,
		`{"method":"hello","params":"x","id":9223372036854775807}`,
		`{"method":`,
		``,
	} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, line []byte) {
		var parsed request

		req, refused := decode(line)
		valid := json.Unmarshal(line, &parsed) == nil

		switch {
		case valid && refused != nil:
			t.Fatalf("refused the request %q", line)
		case !valid && refused == nil:
			t.Fatalf("decoded the broken line %q as %+v", line, req)
		case refused != nil && (refused.Error == nil || refused.Error.Code != codeParse || refused.ID != 0 ||
			refused.JSONRPC != jsonrpcVersion):
			t.Fatalf("refused %q with %+v", line, refused)
		default:
		}

		checkHello(t, line, req, refused == nil)
	})
}

// checkHello fails the run when the hello handshake gives the wrong response to a line.
//
// Parameters:
//   - t: the fuzz run.
//   - line: the line.
//   - req: the request it decodes to.
//   - decoded: whether it decodes.
func checkHello(t *testing.T, line []byte, req request, decoded bool) {
	t.Helper()

	var params helloParams

	opens := decoded && req.Method == methodHello && json.Unmarshal(req.Params, &params) == nil &&
		params.Proto == protoVersion

	resp, next := new(Server).hello(t.Context(), line, nil)

	switch {
	case resp == nil || resp.JSONRPC != jsonrpcVersion:
		t.Fatalf("answered the hello %q with %+v", line, resp)
	case opens && (next != connOpen || resp.Error != nil):
		t.Fatalf("refused the hello %q with %+v", line, resp.Error)
	case !opens && (next != connClosed || resp.Error == nil):
		t.Fatalf("opened the connection for %q", line)
	default:
	}
}
