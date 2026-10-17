// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
)

// TestNewFinder covers the finder asking radio-browser.info and remembering its searches in the
// radio search file of gofi's cache directory.
func TestNewFinder(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	finder, err := newFinder(&root.Flags{DataDir: data})
	require.NoError(t, err)
	assert.NotNil(t, finder.Client)

	resolved, err := dirs.Resolve(data)
	require.NoError(t, err)
	assert.Equal(t, resolved.RadioSearch(), finder.Memory)
}
