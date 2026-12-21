// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package attach

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/ipc/tty"
)

// Fuzz input limits.
const (
	// maxResizeInput is the most bytes of notifications that the fuzz target for resizes reads.
	maxResizeInput = 1 << 16
	// maxLine is the longest line the server's scanner reads from a connection, 32 MiB.
	maxLine = 32 << 20
)

// FuzzFollowResizes feeds arbitrary notification lines to an attached terminal's resize loop and
// checks that it keeps at most one size, and that a size it keeps is the one the last line that is
// a resize notification of a size with a cell gives, cut to 1000 cells each way.
//
// The seed corpus has two good resizes, a resize past 1000 columns, a zero size, another method,
// and broken JSON.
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
		lines.Buffer(make([]byte, 0, bufio.MaxScanTokenSize), maxLine)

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

// lastResize returns the size the last resize notification of a size with a cell gives, cut to 1000
// cells each way.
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
	lines.Buffer(make([]byte, 0, bufio.MaxScanTokenSize), maxLine)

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
