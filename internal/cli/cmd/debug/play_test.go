// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package debug

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestPlayFilesWithoutFiles covers the refusal of a debug play session without files in its
// options.
func TestPlayFilesWithoutFiles(t *testing.T) {
	t.Parallel()

	err := playFiles(t.Context(), playOptions{Out: &bytes.Buffer{}})
	require.ErrorIs(t, err, errNoFiles)
}
