// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package e2e holds gofi's end-to-end tests. They run the real gofi binary in a pseudo-terminal
// and operate it through its keys and its screen, as a browser test operates a web page. This
// package itself contains only this guide.
//
// # Layout
//
//   - e2e/terminal runs a program in a pseudo-terminal and reads its screen.
//   - e2e/harness builds gofi with the null audio sink, gives each run a sandbox and scans it for
//     leaked credentials.
//   - e2e/setup runs gofi's own commands to seed a library and add sources.
//   - e2e/suite provides the Main each test package calls and the helpers several test packages
//     share.
//   - e2e/tests holds the tests, one package per feature, such as e2e/tests/views.
//   - e2e/fixture writes the audio and library files.
//   - e2e/fake has one fake for each outside service, such as e2e/fake/subsonictest.
//
// The fixtures and the fakes have no build tag, because unit tests under internal/ use them too,
// and their own tests run with go test. Everything else is behind the e2e build tag. No package
// of gofi's own build imports any of them.
//
// # Running
//
// task e2e builds gofi once, names the binary in GOFI_E2E_BINARY and runs the test packages one
// at a time. One feature's tests run on their own as well, building gofi first:
//
//	go test -tags e2e -count=1 ./e2e/tests/views
//
// A sandbox gives gofi its own HOME, XDG directories and data directory. Its environment is an
// explicit list, so gofi sees none of the caller's variables but PATH, GOFI_E2E_BINARY among
// them.
//
// # Driver
//
// tools/tuidrive runs gofi the same way and reads commands, one per line, from standard input or
// a FIFO. It prints the screen as text after each one:
//
//	printf 'wait Mezzanine 20s\nkeys /\ntype mezz\nwait Local\nquit\n' |
//		go run -tags e2e ./tools/tuidrive
//
// # Limits
//
// The tests run on Linux and macOS, where pseudo-terminals exist. The sandbox has no keyring, so
// credentials go to the encrypted secrets file. The gofi binary is built without the race
// detector, which covers the test code only.
package e2e
