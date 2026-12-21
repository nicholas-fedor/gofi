// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package harness runs the real gofi binary for end-to-end tests.
//
// [Build] compiles gofi with the e2e tag, which swaps the audio device for a null sink that pulls
// frames in real time. Playback then advances on machines without audio and plays nothing aloud.
//
// [Launch] gives gofi a [Sandbox], runs [Options.Setup] in it, and starts gofi in a pseudo-terminal
// as a [Process].
//
// In a sandbox, HOME, every XDG directory, and the data directory are temporary. Of the caller's
// environment, gofi gets only PATH. Its session bus address is a socket path that nothing listens
// on.
//
// [Process.Close] quits gofi and reports a panic or an exit with an error. It then reads every file
// of the sandbox and reports a leak when one contains a credential of the fakes or the secrets
// file's passphrase in plaintext. [Sandbox.Leaks] looks for others.
//
// Tests use [Start]. Its [TUI] fails the test instead of returning errors and closes gofi when the
// test ends.
//
// Every file but this one is behind the e2e build tag.
package harness
