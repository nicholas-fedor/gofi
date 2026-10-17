// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec" //nolint:depguard // The harness builds and runs the gofi binary under test.
	"path/filepath"
	"runtime"
	"strings"
)

// Build settings.
const (
	// buildTag swaps the audio device for the null sink in the binary under test.
	buildTag = "e2e"
	// modulePath is the module whose root holds main.go.
	modulePath = "github.com/nicholas-fedor/gofi"
	// binaryName is the file name of the built binary.
	binaryName = "gofi"
)

// ErrNoModule is returned when the gofi module root cannot be found.
var ErrNoModule = errors.New("cannot find the gofi module root")

// Build compiles gofi with the null audio sink into dir, using the caller's Go toolchain and
// build cache. Call it once per test run, such as from TestMain, and pass the path on in
// [Options.Binary].
//
// Parameters:
//   - ctx: bounds the build.
//   - dir: the directory that receives the binary.
//
// Returns:
//   - string: the binary's path.
//   - error: [ErrNoModule], or the build failure with the compiler output.
func Build(ctx context.Context, dir string) (string, error) {
	root, err := ModuleRoot()
	if err != nil {
		return "", err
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

// ModuleRoot returns the directory of gofi's go.mod, searched for upwards from this source file
// and then from the working directory.
//
// Returns:
//   - string: the module root.
//   - error: [ErrNoModule] when neither search finds it.
func ModuleRoot() (string, error) {
	var starts []string

	_, file, _, ok := runtime.Caller(0)
	if ok {
		starts = append(starts, filepath.Dir(file))
	}

	wd, err := os.Getwd()
	if err == nil {
		starts = append(starts, wd)
	}

	for _, start := range starts {
		for dir := start; ; dir = filepath.Dir(dir) {
			if isModuleRoot(dir) {
				return dir, nil
			}

			if filepath.Dir(dir) == dir {
				break
			}
		}
	}

	return "", ErrNoModule
}

// isModuleRoot reports whether dir holds the go.mod of the gofi module.
//
// Parameters:
//   - dir: the directory to check.
//
// Returns:
//   - bool: whether dir is the module root.
func isModuleRoot(dir string) bool {
	file, err := os.Open(filepath.Join(dir, "go.mod"))
	if err != nil {
		return false
	}

	defer func() { _ = file.Close() }()

	line, _ := bufio.NewReader(file).ReadString('\n') //nolint:errcheck // A short read has no module line.

	return strings.TrimSpace(line) == "module "+modulePath
}
