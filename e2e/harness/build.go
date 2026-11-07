// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package harness

import (
	"context"
	"fmt"
	"os"
	"os/exec" //nolint:depguard // The harness builds and runs the gofi binary under test.
	"path/filepath"

	"github.com/nicholas-fedor/gofi/e2e/fixture"
)

// Build settings.
const (
	// buildTag swaps the audio device for the null sink in the binary under test.
	buildTag = "e2e"
	// binaryName is the file name of the built binary.
	binaryName = "gofi"
)

// Build compiles gofi with the null audio sink into dir, using the caller's Go toolchain and
// build cache. Call it once per test run, such as from TestMain. Pass the path on in
// [Options.Binary].
//
// Parameters:
//   - ctx: bounds the build.
//   - dir: the directory that receives the binary.
//
// Returns:
//   - string: the binary's path.
//   - error: [fixture.ErrNoModule], or the build failure with the compiler output.
func Build(ctx context.Context, dir string) (string, error) {
	root, err := fixture.ModuleRoot()
	if err != nil {
		return "", fmt.Errorf("build gofi: %w", err)
	}

	bin := filepath.Join(dir, binaryName)

	cmd := exec.CommandContext(ctx, "go", "build", "-tags", buildTag, "-o", bin, ".")

	cmd.Dir = root

	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")

	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("build gofi: %w\n%s", err, out)
	}

	return bin, nil
}
