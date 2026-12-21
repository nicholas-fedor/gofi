// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package bus

import (
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/bustest"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestLocate covers finding the bus. The address in the environment is used first, and otherwise
// only a socket named "bus" in the runtime directory counts.
func TestLocate(t *testing.T) {
	t.Parallel()

	withSocket := t.TempDir()
	var lc net.ListenConfig

	ln, err := lc.Listen(t.Context(), "unix", filepath.Join(withSocket, "bus"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })

	withFile := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(withFile, "bus"), nil, 0o600))

	// tests lists each environment and runtime directory with the address they give.
	tests := []struct {
		name       string
		env        string
		runtimeDir string
		want       string
		wantErr    bool
	}{
		{name: "environment", env: "unix:path=/elsewhere", runtimeDir: withSocket, want: "unix:path=/elsewhere"},
		{
			name: "runtime socket", runtimeDir: withSocket,
			want: "unix:path=" + filepath.Join(withSocket, "bus"),
		},
		{name: "regular file", runtimeDir: withFile, wantErr: true},
		{name: "nothing", runtimeDir: t.TempDir(), wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := locate(tt.env, tt.runtimeDir)
			if tt.wantErr {
				require.ErrorIs(t, err, errUnreachable)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestDial covers connecting to a private bus. It also covers the failures that mean there is
// no bus:
//   - an address with no transport.
//   - a socket nobody listens on.
//   - a peer that hangs up.
//   - a peer that never answers until ctx ends.
func TestDial(t *testing.T) {
	t.Parallel()

	conn, err := dial(t.Context(), bustest.Start(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	assert.NotEmpty(t, conn.Names(), "the bus gave the connection a unique name")

	hangUp := listen(t, func(c net.Conn) { _ = c.Close() })
	silent := listen(t, func(c net.Conn) {
		// Read and never answer, until the client gives up and closes its end.
		go func() {
			_, _ = io.Copy(io.Discard, c)
			_ = c.Close()
		}()
	})

	// tests lists each address that is not a working bus.
	tests := []struct {
		name    string
		address string
	}{
		{name: "no transport", address: "nowhere"},
		{name: "nobody listening", address: "unix:path=" + filepath.Join(t.TempDir(), "bus")},
		{name: "hang up", address: hangUp},
		{name: "silent", address: silent},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
			defer cancel()

			_, err := dial(ctx, tt.address)
			require.ErrorIs(t, err, errUnreachable)
		})
	}
}

// TestConnect covers Linux running the session bus integrations, finding and dialing the bus from
// the environment, and the session with no bus that TestMain sets up.
func TestConnect(t *testing.T) {
	assert.True(t, Supported, "Linux runs the session bus integrations")

	t.Setenv(addressVar, bustest.Start(t))

	conn, err := Connect(t.Context())
	require.NoError(t, err)
	assert.NoError(t, conn.Close())

	t.Setenv(addressVar, "")

	_, err = Connect(t.Context())
	require.ErrorIs(t, err, errUnreachable)
}

// listen returns the address of a Unix socket whose connections are handed to serve.
//
// Parameters:
//   - t: the test that owns the socket.
//   - serve: handles each accepted connection.
//
// Returns:
//   - string: the bus address of the socket.
func listen(t *testing.T, serve func(net.Conn)) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "peer")

	var lc net.ListenConfig

	ln, err := lc.Listen(t.Context(), "unix", path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		for {
			c, acceptErr := ln.Accept()
			if acceptErr != nil {
				return
			}

			serve(c)
		}
	}()

	return "unix:path=" + path
}
