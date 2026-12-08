// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package bus

import (
	"testing"

	"github.com/godbus/dbus/v5"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/bustest"
)

// Names and paths the tests export and own.
const (
	// testName is the name the tests take.
	testName = "org.example.gofi.Test"
	// testFallback is the name owned once testName is taken.
	testFallback = "org.example.gofi.Test.instance2"
	// testPath is the object the tests export.
	testPath dbus.ObjectPath = "/org/example/gofi/Test"
	// testIface is the interface the tests export.
	testIface = "org.example.gofi.Test"
)

// TestOwnRelease covers taking the first name the bus grants, the fallback once another
// connection owns it, no name when both are taken, and a released name another connection can
// then own.
func TestOwnRelease(t *testing.T) {
	t.Parallel()

	address := bustest.Start(t)
	first, second := bustest.Dial(t, address), bustest.Dial(t, address)
	log := zerolog.Nop()

	owned, err := Own(t.Context(), first, testName, testFallback)
	require.NoError(t, err)
	assert.Equal(t, testName, owned)

	owned, err = Own(t.Context(), second, testName, testFallback)
	require.NoError(t, err)
	assert.Equal(t, testFallback, owned, "the fallback while the name is taken")

	_, err = Own(t.Context(), bustest.Dial(t, address), testName, testFallback)
	require.ErrorIs(t, err, errNameTaken)

	Release(t.Context(), first, testName, &log)

	owned, err = Own(t.Context(), second, testName)
	require.NoError(t, err)
	assert.Equal(t, testName, owned, "a released name is free again")

	require.NoError(t, first.Close())

	_, err = Own(t.Context(), first, testName)
	assert.Error(t, err, "a closed connection owns nothing")
}
