// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package notify

import (
	"context"
	"errors"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/desktop/bus"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/followers"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// Notifier shows a notification for each new track, while the notifications.enabled setting is on.
type Notifier struct {
	// session is the session bus connection the integrations share.
	session *bus.Session
	// terminal hands a notification to the terminals gofi runs in, without waiting.
	terminal func(summary, body string)
	// cfg holds the notifications.enabled setting, read before each notification.
	cfg settings.Reader
	// log receives the failures to show a notification.
	log *zerolog.Logger
}

var (
	// ErrNoService is returned when the desktop has no notification service.
	ErrNoService = errors.New("no notification service")
	// ErrUnsupported is returned by [Probe] on systems other than Linux.
	ErrUnsupported = errors.New("desktop notifications are not supported on this system")
)

// The notifications follow playback.
var _ followers.Follower = (*Notifier)(nil)

// New returns a Notifier.
//
// Parameters:
//   - session: the session bus connection the integrations share.
//   - terminal: hands a notification's title line and body to the terminals gofi runs in, without
//     waiting. It is called when the desktop has no notification service.
//   - cfg: holds the notifications.enabled setting, read before each notification.
//   - log: receives the failures to show a notification.
//
// Returns:
//   - *Notifier: the notifier, which [followers.Supervise] runs.
func New(
	session *bus.Session, terminal func(summary, body string), cfg settings.Reader, log *zerolog.Logger,
) *Notifier {
	return &Notifier{session: session, terminal: terminal, cfg: cfg, log: log}
}

// Name names the notifications in the log.
//
// Returns:
//   - string: notifications.
func (n *Notifier) Name() string {
	return "notifications"
}

// Run shows a notification for each new track of states until it closes or ctx is canceled.
//
// Parameters:
//   - ctx: cancellation for the notifications.
//   - states: the snapshots, the current one first.
//
// Returns:
//   - error: always nil.
func (n *Notifier) Run(ctx context.Context, states <-chan playback.State) error {
	out := &fallback{desktop: newDesktop(n.session.Conn), terminal: n.terminal, log: n.log, logged: false}

	newWatcher(out, n.cfg, n.log).watch(ctx, states)

	return nil
}
