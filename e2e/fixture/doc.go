// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package fixture writes the audio and library files that gofi's end-to-end tests and fakes read,
// and finds the module root the shared test data resolves from. It carries no build tag, because
// the fakes under e2e/fake use it from plain unit tests too.
//
// [WriteLibrary] writes albums such as [DefaultLibrary] as silent WAV files with ID3v1 tags.
// [WriteCoverLibrary] writes albums as silent MP3 files whose ID3v2 tags hold a front cover.
// [FLACFile], [WAVFile] and [Silence] make single files and streams, and [SilentFrame] one frame.
package fixture
