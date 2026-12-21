// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloudtest

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
)

const (
	// firstListenPort is the first port [ListenAddress] hands out. The ports from 20000 to 29999
	// lie below the range Linux, macOS, and Windows choose a port from for an address with port 0.
	firstListenPort = 20000
	// listenPorts is how many ports [ListenAddress] hands out before it starts over.
	listenPorts = 10000
	// listenTries is how many ports [ListenAddress] tries before it gives up.
	listenTries = 100
)

// errNoListenPort is the failure of [ListenAddress] when no port it tried was free.
var errNoListenPort = errors.New("no free sign-in port")

// listenPort counts the ports handed out in this test process. All the process's tests share it, so
// no two sign-ins of the process listen on the same port.
//
//nolint:gochecknoglobals // A port must stay unique across every test of the process.
var listenPort = sync.OnceValue(func() *atomic.Int64 {
	var next atomic.Int64

	// Each test process starts at a random point in the range, which makes two processes unlikely
	// to try the same port.
	next.Store(rand.Int64N(listenPorts)) //nolint:gosec // The start spreads processes and guards nothing.

	return &next
})

// ListenAddress returns a loopback address for a sign-in to listen on, such as 127.0.0.1:20417.
//
// Its port lies between 20000 and 29999. No system hands out those ports for 127.0.0.1:0, and no
// other call in the test process returns the same one. The rest of the test run leaves the port
// unused once the sign-in stops listening.
//
// A dial that fails then proves the sign-in stopped. A port another program holds is passed over,
// up to 100 of them.
//
// Parameters:
//   - ctx: bounds each check of a port.
//
// Returns:
//   - string: the address.
//   - error: a failure when none of the ports tried was free.
func ListenAddress(ctx context.Context) (string, error) {
	var config net.ListenConfig

	for range listenTries {
		port := firstListenPort + int(listenPort().Add(1)%listenPorts)
		address := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))

		ln, err := config.Listen(ctx, "tcp", address)
		if err != nil {
			continue
		}

		err = ln.Close()
		if err != nil {
			return "", fmt.Errorf("free %s: %w", address, err)
		}

		return address, nil
	}

	return "", errNoListenPort
}
