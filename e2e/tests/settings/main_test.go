// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package settings_test

import (
	"os"
	"testing"

	"github.com/nicholas-fedor/gofi/e2e/suite"
)

// TestMain runs the tests through the shared build of gofi.
func TestMain(m *testing.M) { os.Exit(suite.Main(m)) }
