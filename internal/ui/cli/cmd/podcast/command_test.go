// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestNewCommand covers the subcommands the podcast command holds, in the order help lists
// them.
func TestNewCommand(t *testing.T) {
	t.Parallel()

	names := make([]string, 0, 8)
	for _, sub := range NewCommand(&root.Flags{}).Commands() {
		names = append(names, sub.Name())
	}

	assert.Equal(t, []string{"add", "episodes", "export", "import", "list", "play", "refresh", "remove"}, names)
}
