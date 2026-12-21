// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package setup prepares a sandbox the way a user would, by running gofi's own commands in it.
//
// [SeedLibrary] and [SeedCoverLibrary] write a fixture library into the sandbox and index it with
// gofi local scan. The Add functions add a source with gofi source add, gofi radio add, or gofi
// podcast add. The Link functions link a scrobbling service with gofi scrobble login.
//
// Those that keep credentials put them in an encrypted secrets file locked with the passphrase they
// take, created with gofi auth init when the sandbox has none. gofi then asks for the file's
// passphrase at start, which [harness.Options.Passphrase] answers.
//
// Every file but this one is behind the e2e build tag.
package setup
