// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package main is the entry point for the gofi terminal music player.
package main

import (
	"os"

	"github.com/nicholas-fedor/gofi/internal/app"
)

// main runs the gofi application.
func main() {
	os.Exit(app.Run())
}
