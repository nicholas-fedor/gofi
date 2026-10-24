// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tray

import (
	"context"
	"encoding/xml"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/desktop/sessionbus"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
)

// tray is gofi serve's StatusNotifierItem and its menu, following the playback snapshots.
type tray struct {
	// ctx bounds the commands the tray starts.
	ctx context.Context //nolint:containedctx // Each D-Bus call the host makes runs under the tray's lifetime.
	// conn is the bus connection.
	conn *dbus.Conn
	// ctrl receives the commands.
	ctrl Controller
	// app opens the TUI and quits gofi serve.
	app App
	// log receives the failures.
	log *zerolog.Logger
	// props are the item's properties.
	props *prop.Properties
	// name is the item's bus name.
	name string
	// items is the menu, from the latest snapshot.
	items []menuItem
	// tip is the tooltip's text, from the latest snapshot.
	tip string
	// pixmaps are gofi's icon, for the tooltip.
	pixmaps []pixmap
	// volume is the latest snapshot's volume.
	volume float64
	// revision counts the menus.
	revision uint32
	// shown reports whether the item holds its bus name.
	shown bool
	// mu guards items, tip, volume and revision.
	mu sync.Mutex
}

// feeds are what the tray's loop follows.
type feeds struct {
	// states are the snapshots.
	states <-chan playback.State
	// changes are the settings' changes.
	changes <-chan struct{}
	// owners are the changes of the tray's owner.
	owners <-chan *dbus.Signal
}

// The host the item registers with, and the waits.
const (
	// watcherName is the bus name of the desktop's tray.
	watcherName = "org.kde.StatusNotifierWatcher"
	// watcherPath is the tray's object.
	watcherPath dbus.ObjectPath = "/StatusNotifierWatcher"
	// commandTimeout bounds a command the tray starts.
	commandTimeout = 5 * time.Second
	// signalBuffer holds the bus signals the loop has not taken yet. godbus drops a signal that
	// finds the channel full, and the tray hears only of its watcher's owner, which changes
	// rarely, so a few slots are enough.
	signalBuffer = 4
	// zeroWidthSpace follows each < of a tooltip, so a host that reads markup finds no tag.
	zeroWidthSpace = "\u200b"
)

// Run shows gofi serve in the desktop's system tray until ctx is canceled: its icon, a tooltip of
// what plays, and a menu of the playback controls, shuffle and repeat, Open gofi and Quit gofi.
// desktop.tray shows or hides it as it changes, and the item registers again with a tray that
// starts after it.
//
// Parameters:
//   - ctx: cancellation for the tray.
//   - ctrl: the controller to watch and drive.
//   - app: opens the TUI and quits gofi serve.
//   - cfg: the settings, with desktop.tray.
//   - log: receives the failures.
//
// Returns:
//   - error: the bus or export failure.
func Run(ctx context.Context, ctrl Controller, app App, cfg SettingReader, log *zerolog.Logger) error {
	conn, err := sessionbus.Connect(ctx)
	if err != nil {
		return fmt.Errorf("tray icon: %w", err)
	}

	defer func() { _ = conn.Close() }()

	return serve(ctx, conn, ctrl, app, cfg, log)
}

// serve runs the tray on conn, as Run does.
//
// Parameters:
//   - ctx: cancellation for the tray.
//   - conn: the session bus.
//   - ctrl: the controller.
//   - app: opens the TUI and quits gofi serve.
//   - cfg: the settings.
//   - log: receives the failures.
//
// Returns:
//   - error: the subscription, bus or export failure.
func serve(
	ctx context.Context, conn *dbus.Conn, ctrl Controller, app App, cfg SettingReader, log *zerolog.Logger,
) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	states, err := ctrl.Subscribe(ctx)
	if err != nil {
		return fmt.Errorf("tray icon: %w", err)
	}

	first, ok := <-states
	if !ok {
		return nil
	}

	icon, err := newTray(ctx, conn, ctrl, app, log, &first)
	if err != nil {
		return fmt.Errorf("tray icon: %w", err)
	}

	owners, err := watchOwners(ctx, conn)
	if err != nil {
		return fmt.Errorf("tray icon: %w", err)
	}

	defer conn.RemoveSignal(owners)
	defer icon.hide()

	icon.loop(ctx, &feeds{states: states, changes: cfg.Changes(ctx), owners: owners}, cfg)

	return nil
}

// newTray exports the item and its menu for a first snapshot.
//
// Parameters:
//   - ctx: the tray's lifetime.
//   - conn: the session bus.
//   - ctrl: the controller.
//   - app: opens the TUI and quits gofi serve.
//   - log: receives the failures.
//   - first: the first snapshot.
//
// Returns:
//   - *tray: the tray, not shown yet.
//   - error: the export failure.
func newTray(
	ctx context.Context, conn *dbus.Conn, ctrl Controller, app App, log *zerolog.Logger, first *playback.State,
) (*tray, error) {
	pixmaps, err := iconPixmaps()
	if err != nil {
		return nil, err
	}

	icon := &tray{
		ctx: ctx, conn: conn, ctrl: ctrl, app: app, log: log, props: nil,
		name:  "org.kde.StatusNotifierItem-" + strconv.Itoa(os.Getpid()) + "-1",
		items: menuOf(first), tip: tooltipOf(first), pixmaps: pixmaps, volume: first.Volume, revision: 1,
		shown: false, mu: sync.Mutex{},
	}

	err = icon.export()
	if err != nil {
		return nil, err
	}

	return icon, nil
}

// emit sends a signal, logging a failure.
//
// Parameters:
//   - path: the object.
//   - name: the signal, with its interface.
//   - values: the signal's values.
func (t *tray) emit(path dbus.ObjectPath, name string, values ...any) {
	err := t.conn.Emit(path, name, values...)
	if err != nil {
		t.log.Debug().Err(err).Str("signal", name).Msg("could not signal the tray")
	}
}

// export puts the item, the menu and their properties and introspection on the bus.
//
// Returns:
//   - error: the export failure.
func (t *tray) export() error {
	props, err := prop.Export(t.conn, itemPath, prop.Map{
		itemInterface: itemProperties(t.toolTip(t.tip), t.pixmaps),
	})
	if err != nil {
		return fmt.Errorf("export the item's properties: %w", err)
	}

	t.props = props

	menuProps, err := prop.Export(t.conn, menuPath, prop.Map{menuInterface: menuObjectProperties()})
	if err != nil {
		return fmt.Errorf("export the menu's properties: %w", err)
	}

	objects := []struct {
		value any
		path  dbus.ObjectPath
		iface string
		props *prop.Properties
	}{
		{value: item{t: t}, path: itemPath, iface: itemInterface, props: props},
		{value: menu{t: t}, path: menuPath, iface: menuInterface, props: menuProps},
	}

	for _, object := range objects {
		err = t.conn.Export(object.value, object.path, object.iface)
		if err != nil {
			return fmt.Errorf("export %s: %w", object.iface, err)
		}

		node := &introspect.Node{
			XMLName: xml.Name{Space: "", Local: ""}, Name: string(object.path),
			Interfaces: []introspect.Interface{
				introspect.IntrospectData, prop.IntrospectData,
				{
					Name: object.iface, Methods: introspect.Methods(object.value), Signals: nil,
					Properties: object.props.Introspection(object.iface), Annotations: nil,
				},
			},
			Children: nil,
		}

		err = t.conn.Export(introspect.NewIntrospectable(node), object.path, "org.freedesktop.DBus.Introspectable")
		if err != nil {
			return fmt.Errorf("export the introspection of %s: %w", object.iface, err)
		}
	}

	return nil
}

// find returns a menu item by id.
//
// Parameters:
//   - id: the item's id.
//
// Returns:
//   - menuItem: the item.
//   - bool: whether the menu has it.
func (t *tray) find(id int32) (menuItem, bool) {
	var (
		found menuItem
		ok    bool
	)

	walk(t.menu(), func(it *menuItem) {
		if it.id == id {
			found, ok = *it, true
		}
	})

	return found, ok
}

// layout returns the menu and its revision.
//
// Returns:
//   - uint32: the revision.
//   - []menuItem: the menu.
func (t *tray) layout() (uint32, []menuItem) {
	t.mu.Lock()
	defer t.mu.Unlock()

	return t.revision, t.items
}

// loop follows the snapshots, desktop.tray and the tray's owner until the subscription ends or
// ctx is canceled.
//
// Parameters:
//   - ctx: cancellation for the loop.
//   - in: what the loop follows.
//   - cfg: the settings.
func (t *tray) loop(ctx context.Context, in *feeds, cfg SettingReader) {
	on := t.wanted(ctx, cfg)
	if on {
		t.show(ctx)
	}

	for {
		select {
		case <-ctx.Done():
			return
		case st, ok := <-in.states:
			if !ok {
				return
			}

			t.update(&st)
		case _, ok := <-in.changes:
			if !ok {
				return
			}

			on = t.follow(ctx, cfg, on)
		case signal := <-in.owners:
			t.rejoin(ctx, signal)
		}
	}
}

// menu returns the menu.
//
// Returns:
//   - []menuItem: the menu.
func (t *tray) menu() []menuItem {
	_, items := t.layout()

	return items
}

// toolTip returns the tooltip of a text. A host such as Plasma reads a tooltip that holds a tag
// as markup, so a title such as <a href="…"> would become a link. The text keeps its lines but
// no control characters, and a zero-width space after each < keeps it from starting a tag,
// while it still shows.
//
// Parameters:
//   - text: the tooltip's text.
//
// Returns:
//   - toolTip: the tooltip.
func (t *tray) toolTip(text string) toolTip {
	safe := strings.ReplaceAll(format.Printable(text, "\n"), "<", "<"+zeroWidthSpace)

	return toolTip{IconName: iconName, IconPixmap: t.pixmaps, Title: appCopy, Description: safe}
}

// update takes a snapshot: the menu and the tooltip change when what they show changes, and the
// host hears of each change.
//
// Parameters:
//   - st: the snapshot.
func (t *tray) update(st *playback.State) {
	items, tip := menuOf(st), tooltipOf(st)

	t.mu.Lock()

	t.volume = st.Volume

	menuChanged := !slices.EqualFunc(items, t.items, sameItem)
	tipChanged := tip != t.tip

	if menuChanged {
		t.items = items
		t.revision++
	}

	t.tip = tip

	revision := t.revision
	t.mu.Unlock()

	if menuChanged {
		t.emit(menuPath, menuInterface+".LayoutUpdated", revision, rootID)
	}

	if tipChanged {
		t.props.SetMust(itemInterface, "ToolTip", t.toolTip(tip))
		t.emit(itemPath, itemInterface+".NewToolTip")
	}
}
