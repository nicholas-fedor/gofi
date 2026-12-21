// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package bus

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/godbus/dbus/v5"

	"github.com/nicholas-fedor/gofi/internal/playback/followers"
)

// Session is the process's one connection to the session bus.
//
// Every desktop integration shares it. It dials the bus when an integration first requests the
// connection, and again once the connection closed, such as after the bus daemon restarted.
//
// Each integration exports its own objects, takes its own names, and registers its own signal
// channels on it, and undoes all three when it stops. The composition root closes it once every
// integration has stopped.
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

var (
	// errUnreachable is returned when the session has no bus, or its bus does not answer.
	//
	// gofi runs on without the desktop integrations then, so it wraps [followers.ErrUnavailable].
	errUnreachable = fmt.Errorf("no session bus: %w", followers.ErrUnavailable)
	// ErrLost is returned by an integration whose bus connection closed, such as when the bus
	// daemon stopped.
	//
	// Its supervisor then connects again.
	ErrLost = errors.New("the session bus connection closed")
)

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

// Conn returns the open connection, or dials one when there is none or it closed.
//
// The connection belongs to the session, which closes it.
//
// Parameters:
//   - ctx: bounds a dial. The connection is still open after the context ends.
//
// Returns:
//   - *dbus.Conn: the connection, ready for calls.
//   - error: the dial's failure, or a failure once the session is closed, both of which wrap
//     [followers.ErrUnavailable].
func (s *Session) Conn(ctx context.Context) (*dbus.Conn, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return nil, fmt.Errorf("%w: the session closed", errUnreachable)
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
