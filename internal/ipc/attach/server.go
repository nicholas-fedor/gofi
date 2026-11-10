// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package attach

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/ipc/tty"
)

// Host takes over the connections of the terminals that attach to gofi serve, and runs the TUI
// on each through its attacher.
type Host struct {
	// attacher runs the TUI on each terminal that attaches.
	attacher tty.Attacher
	// log receives the failures of the attaches.
	log *zerolog.Logger
}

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

// Notifications of an attach.
const (
	// methodResize is the notification that carries an attached terminal's new size.
	methodResize = "resize"
	// methodReplaced is the notification that another terminal took the TUI over.
	methodReplaced = "replaced"
)

// errNoTerminal is returned when an attach brings no terminal.
var errNoTerminal = errors.New("no terminal attached")

var _ ipc.Takeover = Host{}

// NewHost returns the host that runs the TUI on the terminals that attach.
//
// Parameters:
//   - attacher: runs the TUI on each terminal.
//   - log: receives the failures of the attaches.
//
// Returns:
//   - Host: the host, for [ipc.ServerOptions].
func NewHost(attacher tty.Attacher, log *zerolog.Logger) Host {
	return Host{attacher: attacher, log: log}
}

// Accept checks an attach request, which needs a terminal of at least one cell and at most
// 1,000 cells each way.
//
// Parameters:
//   - params: the request's params.
//
// Returns:
//   - *ipc.Error: the refusal, or nil to take the client's terminal next.
func (h Host) Accept(params json.RawMessage) *ipc.Error {
	var attach attachParams

	parsed := json.Unmarshal(params, &attach) == nil
	fitted, sized := fit(attach.Size)

	switch {
	case !parsed || !sized:
		return &ipc.Error{Message: "attach needs a terminal size", Code: ipc.CodeInvalidParams}
	case fitted != attach.Size:
		return &ipc.Error{Message: tooBig, Code: ipc.CodeInvalidParams}
	default:
		return nil
	}
}

// Take takes the terminal an attach hands over and runs the TUI on it. The TUI runs until it
// closes or the client hangs up. Canceling ctx ends it too. While it runs, the client's resize
// notifications reach the TUI. When another terminal takes the TUI over, the client hears of it
// before the connection closes.
//
// Parameters:
//   - ctx: cancellation for the TUI.
//   - conn: the connection.
//   - params: the attach request's params, as [Host.Accept] accepted them.
//   - lines: the scanner reading conn.
//   - note: sends the client a notification.
func (h Host) Take(
	ctx context.Context, conn *net.UnixConn, params json.RawMessage, lines *bufio.Scanner,
	note func(method string, params any) error,
) {
	var attach attachParams

	_ = json.Unmarshal(params, &attach) //nolint:errcheck // Accept decoded the params before the server took conn.

	_ = conn.SetReadDeadline(time.Now().Add(fdTimeout)) //nolint:errcheck // The read below reports it.

	in, screen, err := receiveTerminal(conn)
	if err != nil {
		h.log.Warn().Err(err).Msg("attach brought no terminal")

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

	err = h.attacher.Attach(ctx, &tty.Terminal{
		In: in, Out: screen, Resized: resized, Env: tty.TerminalEnv(attach.Env), Size: attach.Size,
	})

	switch {
	case errors.Is(err, tty.ErrReplaced):
		_ = note(methodReplaced, nil) //nolint:errcheck // The client may be gone already.
	case err != nil:
		h.log.Error().Err(err).Msg("the attached tui failed")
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
