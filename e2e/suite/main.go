// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package suite

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/e2e/harness"
)

// Timeouts of the screens the tests wait for.
const (
	// StartTimeout covers the library scan and the first frame.
	StartTimeout = 20 * time.Second
	// ScreenTimeout covers one frame after a key press.
	ScreenTimeout = 10 * time.Second
)

// Timeouts and settings of the build.
const (
	// binaryEnv names a gofi binary, built with the e2e tag, that spares each test package its own
	// build. Only this package reads it. The sandbox builds gofi's environment from an explicit list
	// that leaves it out.
	binaryEnv = "GOFI_E2E_BINARY"
	// buildTimeout bounds the build of gofi.
	buildTimeout = 5 * time.Minute
)

var (
	// Binary is the gofi binary every test of the package runs, which [Main] sets.
	Binary string
	// Passphrase locks the secrets file of the remote source tests. It is new on every run, so it
	// can match no other text in a sandbox and the leak scan finds only a real leak.
	Passphrase = "e2e-secret-" + rand.Text()
)

// Main runs a test package's tests against gofi with the null audio sink. It uses the binary that
// GOFI_E2E_BINARY names. Without one, it builds gofi into a temporary directory of its own, which
// it removes afterwards. Each test package calls it from TestMain.
//
// Parameters:
//   - m: the package's tests.
//
// Returns:
//   - int: the exit code.
func Main(m *testing.M) int {
	Binary = os.Getenv(binaryEnv)
	if Binary != "" {
		return m.Run()
	}

	dir, err := os.MkdirTemp("", "gofi-e2e-bin-")
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)

		return 1
	}

	defer func() { _ = os.RemoveAll(dir) }()

	ctx, cancel := context.WithTimeout(context.Background(), buildTimeout)
	defer cancel()

	Binary, err = harness.Build(ctx, dir)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)

		return 1
	}

	return m.Run()
}
