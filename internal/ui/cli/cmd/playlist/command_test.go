// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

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

// TestNewCommand covers the subcommands the playlist command holds, in the order help lists
// them.
func TestNewCommand(t *testing.T) {
	t.Parallel()

	names := make([]string, 0, 9)
	for _, sub := range NewCommand(&root.Flags{}).Commands() {
		names = append(names, sub.Name())
	}

	assert.Equal(t, []string{"add", "create", "delete", "list", "move", "play", "remove", "rename", "show"}, names)
}
