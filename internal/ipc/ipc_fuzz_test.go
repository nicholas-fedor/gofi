// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/ipc/tty"
)

// maxResizeInput is the most notification bytes the resize fuzz target reads.
const maxResizeInput = 1 << 16

// FuzzDecode feeds arbitrary lines to the request decoder and the hello handshake, as any local
// client can send. The decoder refuses exactly the lines that are not a JSON request. Its
// refusal is a parse error response with ID 0. The handshake always answers with a JSON-RPC 2.0
// response. It opens the connection only for a hello in this protocol version. It refuses
// everything else with an error that closes it.
//
// The seed corpus holds a good hello, a hello in another version, a request before the hello, an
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
		case refused != nil && (refused.Error == nil || refused.Error.Code != CodeParse || refused.ID != 0 ||
			refused.JSONRPC != jsonrpcVersion):
			t.Fatalf("refused %q with %+v", line, refused)
		default:
		}

		checkHello(t, line, req, refused == nil)
	})
}

// FuzzFollowResizes feeds arbitrary notification lines to an attached terminal's resize loop and
// checks that it keeps at most one size, and that a size it keeps is the one the last line that
// is a resize notification of a size with a cell gives, cut to 1000 cells each way.
//
// The seed corpus holds two good resizes, a resize past 1000 columns, a zero size, another
// method and broken JSON.
func FuzzFollowResizes(f *testing.F) {
	f.Add([]byte(`{"jsonrpc":"2.0","method":"resize","params":{"width":80,"height":24}}` + "\n" +
		`{"jsonrpc":"2.0","method":"resize","params":{"width":200,"height":50}}`))
	f.Add([]byte(`{"method":"resize","params":{"width":1001,"height":24}}` + "\n" +
		`{"method":"resize","params":{"width":0,"height":0}}`))
	f.Add([]byte(`{"method":"status","params":{"width":80,"height":24}}` + "\n" + `{"method":"resize","params":`))

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > maxResizeInput {
			return
		}

		conn, peer := net.Pipe()

		defer func() { _ = conn.Close() }()
		defer func() { _ = peer.Close() }()

		lines := bufio.NewScanner(bytes.NewReader(data))
		lines.Buffer(make([]byte, 0, bufio.MaxScanTokenSize), maxMessage)

		resized := make(chan tty.Size, 1)

		followResizes(conn, lines, resized)

		want, ok := lastResize(data)

		select {
		case got := <-resized:
			if !ok || got != want {
				t.Fatalf("kept the size %+v, want %+v (%v)", got, want, ok)
			}
		default:
			if ok {
				t.Fatalf("kept no size, want %+v", want)
			}
		}
	})
}

// checkHello fails the run when the hello handshake answers a line wrongly.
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
		params.Proto == ProtoVersion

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

// lastResize returns the size the last resize notification of a size with a cell gives, cut to
// 1000 cells each way.
//
// Parameters:
//   - data: the notification lines.
//
// Returns:
//   - [tty.Size]: the size.
//   - bool: whether any line gives one.
func lastResize(data []byte) (tty.Size, bool) {
	var (
		last  tty.Size
		found bool
	)

	lines := bufio.NewScanner(bytes.NewReader(data))
	lines.Buffer(make([]byte, 0, bufio.MaxScanTokenSize), maxMessage)

	for lines.Scan() {
		var note sizeNote

		if json.Unmarshal(lines.Bytes(), &note) != nil || note.Method != methodResize {
			continue
		}

		if size := note.Params; size.Width > 0 && size.Height > 0 {
			last, found = tty.Size{Width: min(size.Width, 1000), Height: min(size.Height, 1000)}, true
		}
	}

	return last, found
}
