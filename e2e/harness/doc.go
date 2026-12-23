// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package harness runs the real gofi binary for end-to-end tests.
//
// [Build] compiles gofi with the e2e tag, which swaps the audio device for a null sink that pulls
// frames in real time. Playback then advances on machines without audio and plays nothing aloud.
//
// A [Sandbox] is the isolated home of a gofi. HOME, every XDG directory, and the data directory are
// temporary. Of the caller's environment, gofi gets only PATH. Its session bus address is a socket path
// that nothing listens on.
//
// [Launch] starts gofi in a sandbox, in a pseudo-terminal, as a [Process]. [Process.Close] quits gofi and
// reports a panic or an exit with an error.
//
// [Sandbox.Close] reads every file of the sandbox and removes it. It reports a leak when a file contains
// a credential of the fakes or the secrets file's passphrase in plaintext. [Sandbox.Leaks] looks for
// others. Whoever creates a sandbox closes it, once every gofi in it has exited.
//
// Tests use [Start], which creates the sandbox too. Its [TUI] fails the test instead of returning errors.
// When the test ends, gofi closes and then the sandbox. [TempSandbox] and [StartIn] are for tests that
// run more than one gofi in a sandbox.
//
// Every file but this one is behind the e2e build tag.
package harness
