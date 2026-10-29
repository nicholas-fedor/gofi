// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"
	"fmt"
)

// ownTUIMessage is the error of a quit sent to a gofi that runs its own TUI.
const ownTUIMessage = "gofi runs its own TUI, so quit it there"

// Quit stops gofi serve, which answers before it stops.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - error: an [*Error] when gofi runs its own TUI, or the call's failure.
func (c *Client) Quit(ctx context.Context) error {
	err := c.call(ctx, methodQuit, nil, nil)
	if err != nil {
		return fmt.Errorf("quit: %w", err)
	}

	return nil
}

// answerQuit answers a quit. gofi serve stops once the response is sent. A gofi that runs its
// own TUI refuses, since its TUI quits it.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *response: the response.
//   - connState: the state that stops gofi serve once the response is sent, or the one that keeps
//     answering requests when gofi runs its own TUI.
func (s *Server) answerQuit(req *request) (*response, connState) {
	if s.quit == nil {
		return failure(req.ID, &Error{Message: ownTUIMessage, Code: CodeFailed}), connOpen
	}

	return success(req.ID, nil), connQuitting
}
