// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package notify

import (
	"bytes"
	"runtime"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/desktop/notify/mocks"
)

// TestFollow covers a session without a bus, which the log names at Info on Linux, and the other
// systems, where the notifications end at once with nothing to log.
func TestFollow(t *testing.T) {
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+t.TempDir()+"/bus")

	var buf bytes.Buffer

	log := zerolog.New(&buf)
	Follow(t.Context(), mocks.NewMockSubscriber(t), mocks.NewMockSettingReader(t), &log)

	if runtime.GOOS != "linux" {
		assert.Empty(t, buf.String())

		return
	}

	assert.Contains(t, buf.String(), `"level":"info"`)
	assert.Contains(t, buf.String(), `"integration":"notifications"`)
}
