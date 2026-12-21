// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package dirstest runs a package's tests away from the real home directory. A package whose tests
// use gofi's directories, a session, or the session bus calls [RunIsolated] from its TestMain:
//
//	func TestMain(m *testing.M) {
//		os.Exit(dirstest.RunIsolated(m))
//	}
package dirstest
