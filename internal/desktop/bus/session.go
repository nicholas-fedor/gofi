// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package bus

import (
	"context"
	"fmt"
	"sync"

	"github.com/godbus/dbus/v5"
)

// Session is the process's one connection to the session bus, which every desktop integration
// shares. It dials the bus when an integration first asks for it, and again once the connection
// closed, such as after the bus daemon restarted. Each integration exports its own objects, owns
// its own names and registers its own signal channels on it, and takes them back when it stops.
// The composition root closes it once every integration has stopped.
//
// A Session is safe for concurrent use.
type Session struct {
	// conn is the open connection, or nil before the first dial.
	conn *dbus.Conn
	// dial opens a new connection.
	dial func(ctx context.Context) (*dbus.Conn, error)
	// mu guards conn and closed.
	mu sync.Mutex
	// closed reports whether Close ran, after which no connection is dialed.
	closed bool
}

// NewSession returns a session that has not dialed yet.
//
// Parameters:
//   - dial: opens a connection, such as [Connect] for the desktop's own bus.
//
// Returns:
//   - *Session: the session.
func NewSession(dial func(ctx context.Context) (*dbus.Conn, error)) *Session {
	return &Session{conn: nil, dial: dial, mu: sync.Mutex{}, closed: false}
}

// Close closes the connection, and no other is dialed after it. It is safe to call more than
// once.
//
// Returns:
//   - error: the close's failure.
func (s *Session) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.closed = true

	if s.conn == nil {
		return nil
	}

	conn := s.conn

	s.conn = nil

	err := conn.Close()
	if err != nil {
		return fmt.Errorf("close the session bus: %w", err)
	}

	return nil
}

// Conn returns the open connection, or dials one when there is none or it closed. The connection
// belongs to the session: an integration never closes it.
//
// Parameters:
//   - ctx: bounds a dial. The connection outlives it.
//
// Returns:
//   - *dbus.Conn: the connection, ready for calls.
//   - error: the dial's failure, wrapping [ErrUnreachable], or [ErrUnreachable] once the session
//     is closed.
func (s *Session) Conn(ctx context.Context) (*dbus.Conn, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return nil, fmt.Errorf("%w: the session closed", ErrUnreachable)
	}

	if s.conn != nil && s.conn.Connected() {
		return s.conn, nil
	}

	conn, err := s.dial(ctx)
	if err != nil {
		return nil, err
	}

	s.conn = conn

	return conn, nil
}
