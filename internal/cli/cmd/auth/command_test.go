// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// openSession opens a session in a fresh data directory, closed when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *session.Session: the session.
func openSession(t *testing.T) *session.Session {
	t.Helper()

	sess, err := session.Open(t.Context(), storetest.DataDir(t))
	require.NoError(t, err)

	t.Cleanup(func() { _ = sess.Close() })

	return sess
}
