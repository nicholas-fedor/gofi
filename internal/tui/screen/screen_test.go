// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package screen_test

import (
	"os"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus, since
// every rig opens a session under them.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}
