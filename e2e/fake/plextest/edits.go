// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

// Change makes each music library say its content changed.
func (f *Fake) Change() {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.changed++
}

// Move moves the file of the track with ratingKey, as a server does once the file is replaced. The
// track's part key changes, and its old part key answers 404.
//
// Parameters:
//   - ratingKey: the track's rating key, such as 330.
func (f *Fake) Move(ratingKey string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	part := &f.library.items[ratingKey].item.Media[0].Part[0]

	f.gone[part.Key] = true
	part.Key = "/library/parts/" + ratingKey + "/2/file.flac"
}

// Retitle gives an item another title, as an edit on the server does.
//
// Parameters:
//   - ratingKey: the item's rating key, such as 320.
//   - title: the title.
func (f *Fake) Retitle(ratingKey, title string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.library.items[ratingKey].item.Title = title
}

// Scan makes each music library say the server scans it now, or that the scan ended.
//
// Parameters:
//   - scanning: whether the server scans its music libraries.
func (f *Fake) Scan(scanning bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.scanning = scanning
}
