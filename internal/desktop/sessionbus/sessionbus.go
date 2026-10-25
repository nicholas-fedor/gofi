// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sessionbus

import (
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/playback/followers"
)

var (
	// ErrUnreachable is returned when the session has no bus, or its bus does not answer. gofi
	// runs on without the desktop integrations then, so it wraps [followers.ErrUnavailable].
	ErrUnreachable = fmt.Errorf("no session bus: %w", followers.ErrUnavailable)
	// ErrLost is returned by an integration whose bus connection closed, such as when the bus
	// daemon stopped, for its supervisor to connect again.
	ErrLost = errors.New("the session bus connection closed")
)
