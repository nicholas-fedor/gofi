// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloudtest

import (
	"net"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestListenAddress covers the addresses handed out: each is on 127.0.0.1 with a port from 20000
// to 29999, each port is new, and a port another listener holds is passed over.
func TestListenAddress(t *testing.T) {
	t.Parallel()

	var config net.ListenConfig

	seen := map[string]bool{}

	for range 20 {
		address, err := ListenAddress(t.Context())
		require.NoError(t, err)

		host, port, err := net.SplitHostPort(address)
		require.NoError(t, err)
		assert.Equal(t, "127.0.0.1", host)

		number, err := strconv.Atoi(port)
		require.NoError(t, err)
		assert.GreaterOrEqual(t, number, 20000)
		assert.Less(t, number, 30000)
		assert.False(t, seen[port], "a port is handed out once")

		seen[port] = true
	}

	// The next port is held, so the one after it comes out.
	held := net.JoinHostPort("127.0.0.1",
		strconv.Itoa(firstListenPort+int((listenPort().Load()+1)%listenPorts)))

	ln, err := config.Listen(t.Context(), "tcp", held)
	if err != nil {
		t.Skipf("another program holds %s", held)
	}

	t.Cleanup(func() { _ = ln.Close() })

	address, err := ListenAddress(t.Context())
	require.NoError(t, err)
	assert.NotEqual(t, held, address, "a held port is passed over")
}
