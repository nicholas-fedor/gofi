// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/ipc/tty"
)

// attachParams are the params of the attach method.
type attachParams struct {
	// Env is the attaching gofi's environment.
	Env []string `json:"env"`
	// Size is the terminal's size.
	Size tty.Size `json:"size"`
}

// sizeNote is a notification that carries an attached terminal's new size.
type sizeNote struct {
	// JSONRPC is the JSON-RPC version.
	JSONRPC string `json:"jsonrpc"`
	// Method is "resize".
	Method string `json:"method"`
	// Params is the new size.
	Params tty.Size `json:"params"`
}

// replacedNote is the notification that another terminal took the TUI over.
type replacedNote struct {
	// JSONRPC is the JSON-RPC version.
	JSONRPC string `json:"jsonrpc"`
	// Method is "replaced".
	Method string `json:"method"`
}

// Limits of an attach.
const (
	// fdTimeout is how long the server waits for the terminal after it accepts an attach.
	fdTimeout = 5 * time.Second
	// maxSide is the most columns or rows an attached terminal may have. The TUI draws a cell
	// of memory per cell of the screen, so a client cannot make it draw a screen of any size.
	maxSide = 1000
	// tooBig is the refusal of an attach from a terminal of more than 1,000 columns or rows.
	tooBig = "attach takes a terminal of at most 1000 columns and 1000 rows"
)

// errNoTerminal is returned when an attach brings no terminal.
var errNoTerminal = errors.New("no terminal attached")

// answerAttach checks an attach request, which needs an attacher, a Unix socket and a terminal
// of at least one cell and at most 1,000 cells each way.
//
// Parameters:
//   - conn: the connection the request came on.
//   - req: the request.
//
// Returns:
//   - *response: the reply.
//   - connState: the state that takes the client's terminal next, or the one that keeps answering
//     requests after a refusal.
func (s *Server) answerAttach(conn net.Conn, req *request) (*response, connState) {
	var params attachParams

	_, unix := conn.(*net.UnixConn)
	parsed := json.Unmarshal(req.Params, &params) == nil
	fitted, sized := fit(params.Size)

	switch {
	case s.attacher == nil:
		return failure(req.ID, &Error{Message: "unknown method " + req.Method, Code: CodeMethodNotFound}), connOpen
	case !unix:
		return failure(req.ID, &Error{Message: "attach needs a unix socket", Code: CodeInvalidParams}), connOpen
	case !parsed || !sized:
		return failure(req.ID, &Error{Message: "attach needs a terminal size", Code: CodeInvalidParams}), connOpen
	case fitted != params.Size:
		return failure(req.ID, &Error{Message: tooBig, Code: CodeInvalidParams}), connOpen
	default:
		return success(req.ID, nil), connAttaching
	}
}

// attach takes the terminal an attach request hands over and runs the TUI on it. The TUI runs
// until it closes or the client hangs up. Canceling ctx ends it too. While it runs, the client's
// resize notifications reach the TUI. When another terminal takes the TUI over, the client hears
// of it before the connection closes.
//
// Parameters:
//   - ctx: cancellation for the TUI.
//   - conn: the connection.
//   - lines: the scanner reading conn.
//   - out: the encoder writing to conn.
//   - line: the attach request, as the server accepted it.
func (s *Server) attach(ctx context.Context, conn *net.UnixConn, lines *bufio.Scanner, out *json.Encoder, line []byte) {
	req, _ := decode(line)

	var params attachParams

	_ = json.Unmarshal(req.Params, &params) //nolint:errcheck // The server decoded the request before accepting it.

	_ = conn.SetReadDeadline(time.Now().Add(fdTimeout)) //nolint:errcheck // The read below reports it.

	in, screen, err := receiveTerminal(conn)
	if err != nil {
		s.log.Warn().Err(err).Msg("attach brought no terminal")

		return
	}

	defer func() { _ = in.Close() }()
	defer func() { _ = screen.Close() }()

	ctx, cancel := context.WithCancel(ctx)
	resized := make(chan tty.Size, 1)

	var wg sync.WaitGroup

	wg.Go(func() {
		defer cancel()

		followResizes(conn, lines, resized)
	})

	err = s.attacher.Attach(ctx, &tty.Terminal{
		In: in, Out: screen, Resized: resized, Env: tty.TerminalEnv(params.Env), Size: params.Size,
	})

	switch {
	case errors.Is(err, tty.ErrReplaced):
		//nolint:errcheck // The client may be gone already.
		_ = writeLine(conn, out, replacedNote{JSONRPC: jsonrpcVersion, Method: methodReplaced})
	case err != nil:
		s.log.Error().Err(err).Msg("the attached tui failed")
	default:
	}

	cancel()

	_ = conn.Close()

	wg.Wait()
}

// followResizes reads the attached client's resize notifications until it hangs up, keeping
// only the latest size in resized. A size past 1,000 cells either way is cut to 1,000, and a size
// with no cell is ignored.
//
// Parameters:
//   - conn: the connection, whose read deadline is lifted.
//   - lines: the scanner reading conn.
//   - resized: holds the latest size, one slot.
func followResizes(conn net.Conn, lines *bufio.Scanner, resized chan tty.Size) {
	_ = conn.SetReadDeadline(time.Time{}) //nolint:errcheck // A failed read below ends the loop.

	for lines.Scan() {
		var note sizeNote

		if json.Unmarshal(lines.Bytes(), &note) != nil || note.Method != methodResize {
			continue
		}

		size, sized := fit(note.Params)
		if !sized {
			continue
		}

		select {
		case <-resized:
		default:
		}

		resized <- size
	}
}

// fit returns size cut to the 1,000 cells each way the TUI draws, and whether it has a cell to
// draw.
//
// Parameters:
//   - size: the terminal's size.
//
// Returns:
//   - tty.Size: the size the TUI draws.
//   - bool: whether the terminal has at least one cell.
func fit(size tty.Size) (tty.Size, bool) {
	fitted := tty.Size{Width: min(size.Width, maxSide), Height: min(size.Height, maxSide)}

	return fitted, size.Width > 0 && size.Height > 0
}
