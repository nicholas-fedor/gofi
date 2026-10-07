// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

// testRegistry returns a small registry with one setting of each kind, including an
// int with fixed choices, so tests do not depend on the built-in settings.
func testRegistry() *Registry {
	return NewRegistry([]Def{
		{Key: "audio.rate", Kind: KindInt, Default: "44100", Choices: []string{"44100", "48000"}},
		{Key: "audio.level", Kind: KindInt, Default: "5"},
		{Key: "ui.mouse", Kind: KindBool, Default: "true"},
		{Key: "ui.theme", Kind: KindString, Default: "gofi"},
		{Key: "library.paths", Kind: KindPaths, Default: "[]"},
	})
}
