// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sessionbus

import (
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/playback/followers"
)

// ErrUnreachable is returned when the session has no bus, or its bus does not answer. gofi runs
// on without the desktop integrations then, so it wraps [followers.ErrUnavailable].
var ErrUnreachable = fmt.Errorf("no session bus: %w", followers.ErrUnavailable)
