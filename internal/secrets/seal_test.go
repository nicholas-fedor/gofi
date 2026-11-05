// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secrets

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestReplaceFileFailure covers a write into a missing directory failing without leaving a
// temporary file behind.
func TestReplaceFileFailure(t *testing.T) {
	t.Parallel()

	require.Error(t, replaceFile(filepath.Join(t.TempDir(), "missing", "secrets.age"), []byte("x")))
}
