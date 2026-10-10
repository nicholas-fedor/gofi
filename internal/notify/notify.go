// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package notify

import (
	"context"
	"errors"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Subscriber streams playback snapshots.
type Subscriber interface {
	// Subscribe delivers the latest snapshot until ctx is canceled, then closes the channel.
	Subscribe(ctx context.Context) (<-chan playback.State, error)
}

// SettingReader reads boolean settings.
type SettingReader interface {
	// Bool returns the value of the boolean setting key.
	Bool(ctx context.Context, key string) (bool, error)
}

var (
	// ErrNoService is returned by [Probe] when the session bus has no notification service.
	ErrNoService = errors.New("no notification service")
	// ErrUnsupported is returned by [Probe] on systems without desktop notifications.
	ErrUnsupported = errors.New("desktop notifications are not supported on this system")
)
