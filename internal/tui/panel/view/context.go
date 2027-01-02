// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package view

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// BackgroundZone is the main panel where no zone of the view lies. A right click there opens the
// view's own menu, such as a list's Sort… and Refresh, which the view gives for this tag.
type BackgroundZone struct{}

// PlayNextMsg asks the open view to have what its cursor is on play right after what plays.
type PlayNextMsg struct{}

// ContextMenu is a view's part of the context menu of the row a right click hit. It has the title
// the menu shows and the entries that are the view's own. The TUI adds the entries the shared keys
// act with on the row [Shown.Focused] returns.
type ContextMenu struct {
	// Title names the row, such as a track's title.
	Title string
	// Entries are the view's own entries, such as Play, each naming the key that does the same.
	Entries []menu.ContextItem
	// Places are the view's own places, such as Open Queue, which follow the row's own places.
	Places []menu.ContextItem
}

// sleepWaits are the waits the sleep timer's choices offer.
var sleepWaits = []time.Duration{15 * time.Minute, 30 * time.Minute, 45 * time.Minute, time.Hour, 2 * time.Hour}

// BrowseEntries returns the entries every list of a source has, which are Source…, Find…, and
// Refresh.
//
// Returns:
//   - []menu.ContextItem: the entries.
func BrowseEntries() []menu.ContextItem {
	return []menu.ContextItem{
		{Ask: nil, Label: caption.SourceMenuLabel, Key: keymap.SourceMenu},
		{Ask: nil, Label: caption.FindLabel, Key: keymap.Find},
		{Ask: nil, Label: caption.RefreshLabel, Key: keymap.Refresh},
	}
}

// CopyAddressEntry returns the Copy address entry of a context menu, which copies an address, such
// as a station's stream address or a server's.
//
// Parameters:
//   - address: the address.
//
// Returns:
//   - menu.ContextItem: the entry.
func CopyAddressEntry(address string) menu.ContextItem {
	return menu.ContextItem{Ask: ask.CopyMsg{Text: address}, Label: caption.CopyAddressLabel, Key: ""}
}

// LayoutEntry returns the entry that switches a list between its rows and its grid.
//
// Parameters:
//   - label: the layout the list does not show yet, [caption.ShowGridLabel], or
//     [caption.ShowListLabel].
//
// Returns:
//   - menu.ContextItem: the entry.
func LayoutEntry(label string) menu.ContextItem {
	return menu.ContextItem{Ask: nil, Label: label, Key: keymap.ViewToggle}
}

// SortEntry returns the entry that opens a list's sort menu.
//
// Returns:
//   - menu.ContextItem: the entry.
func SortEntry() menu.ContextItem {
	return menu.ContextItem{Ask: nil, Label: caption.SortLabel, Key: keymap.SortMenu}
}

// CollectionEntries returns the entries the context menu of a collection of tracks takes, such as
// an album's or a playlist's. Those are Open, Play, Shuffle, and Add to queue.
//
// Parameters:
//   - play: the ask that plays the collection from its first track.
//   - shuffle: the ask that turns shuffle on and plays the collection.
//
// Returns:
//   - []menu.ContextItem: the entries.
func CollectionEntries(play, shuffle tea.Msg) []menu.ContextItem {
	return []menu.ContextItem{
		{Ask: nil, Label: caption.OpenLabel, Key: keymap.Enter},
		{Ask: play, Label: caption.PlayLabel, Key: ""},
		{Ask: shuffle, Label: caption.ShuffleLabel, Key: ""},
		{Ask: nil, Label: caption.AddToQueueLabel, Key: keymap.Add},
	}
}

// PlayEntries returns the Play, Play next, and Add to queue entries. They are for the context menu
// of a track in a list where enter plays the track and a adds it.
//
// Returns:
//   - []menu.ContextItem: the entries.
func PlayEntries() []menu.ContextItem {
	return []menu.ContextItem{
		{Ask: nil, Label: caption.PlayLabel, Key: keymap.Enter},
		{Ask: PlayNextMsg{}, Label: caption.PlayNextLabel, Key: ""},
		{Ask: nil, Label: caption.AddToQueueLabel, Key: keymap.Add},
	}
}

// PlayingMenu returns the context menu of what plays, titled with the current item. Its entries are
// Pause or Play, Stop unless stopped, Sleep timer…, which opens the timer's choices, Next,
// Previous, and Open Queue as a place.
//
// Parameters:
//   - st: the playback state.
//
// Returns:
//   - ContextMenu: the menu.
//   - Row: the current item's row, on which the shared entries act.
//   - bool: whether an item is current.
func PlayingMenu(st *playback.State) (ContextMenu, Row, bool) {
	item, ok := st.CurrentItem()
	if !ok {
		return ContextMenu{}, Row{}, false
	}

	row := ItemRow(&item)

	toggle := caption.PlayLabel
	if st.Status == playback.StatusPlaying {
		toggle = caption.PauseLabel
	}

	entries := []menu.ContextItem{{Ask: nil, Label: toggle, Key: keymap.Space}}

	if st.Status != playback.StatusStopped {
		entries = append(entries, menu.ContextItem{Ask: ask.StopMsg{}, Label: caption.StopLabel, Key: ""})
	}

	entries = append(entries,
		menu.ContextItem{
			Ask: menu.Sub{Title: caption.SleepTimerTitle, Entries: sleepChoices(st)}, Label: caption.SleepTimerLabel,
			Key: "",
		},
		menu.ContextItem{Ask: nil, Label: caption.NextLabel, Key: keymap.Next},
		menu.ContextItem{Ask: nil, Label: caption.PreviousLabel, Key: keymap.Prev},
	)

	openQueue := menu.ContextItem{
		Ask: OpenTabMsg{Tab: TabQueue}, Label: caption.OpenQueueLabel, Key: TabQueue.Key(),
	}

	return ContextMenu{Title: row.Title(), Entries: entries, Places: []menu.ContextItem{openQueue}}, row, true
}

// sleepChoices returns the sleep timer's choices. Those are a wait of 15, 30, or 45 minutes, an
// hour, or two hours, or the end of the track, and Off while a timer is set.
//
// Parameters:
//   - st: the playback state, for whether a timer is set.
//
// Returns:
//   - []menu.ContextItem: the choices.
func sleepChoices(st *playback.State) []menu.ContextItem {
	choices := make([]menu.ContextItem, 0, len(sleepWaits)+1+1)

	for _, wait := range sleepWaits {
		choices = append(choices, menu.ContextItem{
			Ask: ask.SleepMsg{Wait: wait, TrackEnd: false}, Label: format.Minutes(wait), Key: "",
		})
	}

	choices = append(choices, menu.ContextItem{
		Ask: ask.SleepMsg{Wait: 0, TrackEnd: true}, Label: caption.TrackEndLabel, Key: "",
	})

	if st.Sleep.On() {
		choices = append(choices, menu.ContextItem{
			Ask: ask.SleepMsg{Wait: 0, TrackEnd: false}, Label: caption.SleepOffLabel, Key: "",
		})
	}

	return choices
}

// QueueEntries returns the entries a queue entry's context menu takes from the queue's keys. Those
// are Play, Move up unless the entry is first, Move down unless it is last, and Remove.
//
// Parameters:
//   - at: the entry's position in play order.
//   - count: how many entries the queue holds.
//
// Returns:
//   - []menu.ContextItem: the entries.
func QueueEntries(at, count int) []menu.ContextItem {
	entries := []menu.ContextItem{{Ask: nil, Label: caption.PlayLabel, Key: keymap.Enter}}

	if at > 0 {
		entries = append(entries, menu.ContextItem{Ask: nil, Label: caption.MoveUpLabel, Key: keymap.MoveUp})
	}

	if at < count-1 {
		entries = append(entries, menu.ContextItem{Ask: nil, Label: caption.MoveDownLabel, Key: keymap.MoveDown})
	}

	return append(entries, menu.ContextItem{Ask: nil, Label: caption.RemoveLabel, Key: keymap.Remove})
}

// TrackEntries returns the [PlayEntries] and then Add album. They are for the context menu of a
// track in a list where A also adds the track's album.
//
// Returns:
//   - []menu.ContextItem: the entries.
func TrackEntries() []menu.ContextItem {
	return append(PlayEntries(), menu.ContextItem{Ask: nil, Label: caption.AddAlbumLabel, Key: keymap.AddAlbum})
}
