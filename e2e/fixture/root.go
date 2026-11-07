// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package fixture

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// modulePath is the module whose root holds main.go.
const modulePath = "github.com/nicholas-fedor/gofi"

// ErrNoModule is returned when the gofi module root cannot be found.
var ErrNoModule = errors.New("cannot find the gofi module root")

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
