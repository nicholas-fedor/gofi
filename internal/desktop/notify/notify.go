// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package notify

import (
	"errors"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/desktop/bus"
	"github.com/nicholas-fedor/gofi/internal/playback/followers"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// Notifier shows a desktop notification for each new track, while the notifications.enabled
// setting is on.
type Notifier struct {
	// session is the session bus connection the integrations share.
	session *bus.Session
	// cfg holds the notifications.enabled setting, read before each notification.
	cfg settings.Reader
	// log receives the failures to show a notification.
	log *zerolog.Logger
}

var (
	// ErrNoService is returned by [Probe] when the session bus has no notification service.
	ErrNoService = errors.New("no notification service")
	// ErrUnsupported is returned by [Probe] on systems without desktop notifications.
	ErrUnsupported = errors.New("desktop notifications are not supported on this system")
)

// The notifications follow playback.
var _ followers.Follower = (*Notifier)(nil)

// New returns a Notifier.
//
// Parameters:
//   - session: the session bus connection the integrations share.
//   - cfg: holds the notifications.enabled setting, read before each notification.
//   - log: receives the failures to show a notification.
//
// Returns:
//   - *Notifier: the notifier, which [followers.Supervise] runs.
func New(session *bus.Session, cfg settings.Reader, log *zerolog.Logger) *Notifier {
	return &Notifier{session: session, cfg: cfg, log: log}
}

// Name names the notifications in the log.
//
// Returns:
//   - string: notifications.
func (n *Notifier) Name() string {
	return "notifications"
}
