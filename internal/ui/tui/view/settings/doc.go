// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package settings is the Settings view, which shows in place of the open tab. The section list
// is at the left, and the section under its cursor is at the right. The Appearance section
// previews the theme under the cursor at once. It keeps the theme on enter and puts back the kept
// one on esc. Its buttons export the theme or ask the caller for the theme editor and the Import
// theme dialog. The other sections change the settings at once, one write at a time per setting.
// They ask the caller by message for what they cannot do themselves: the Sources view, the first
// run, the folder and scrobble link dialogs, and a rescan of the music folders. The view reads the
// Sources view and the scrobbler's report through narrow interfaces. Its reads and writes run
// outside the update loop and hand their outcome back as messages for Update.
package settings
