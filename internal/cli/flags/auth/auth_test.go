// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBind covers --backend defaulting to the keyring and taking another value.
func TestBind(t *testing.T) {
	t.Parallel()

	var flags InitFlags

	set := pflag.NewFlagSet("init", pflag.ContinueOnError)
	flags.Bind(set)
	assert.Equal(t, "keyring", flags.Backend)

	require.NoError(t, set.Parse([]string{"--backend", "file"}))
	assert.Equal(t, "file", flags.Backend)
}
