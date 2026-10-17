// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package dirstest runs a package's tests away from the real home directory. A package whose tests
// resolve gofi's directories, open a session or reach the session bus calls [RunIsolated] from its
// TestMain:
//
//	func TestMain(m *testing.M) {
//		os.Exit(dirstest.RunIsolated(m))
//	}
package dirstest
