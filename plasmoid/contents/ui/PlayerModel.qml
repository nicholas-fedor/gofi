// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

pragma ComponentBehavior: Bound

import QtQuick
import QtQml.Models
import org.kde.plasma.workspace.dbus as DBus

// Owns the D-Bus connection to gofi and turns its snapshot into what the views show. Every view
// binds to this object only. It talks to gofi only while gofi owns its bus name, so the widget
// never starts gofi on its own: only Start gofi does.
QtObject {
    id: gofi

    readonly property string busName: "com.nickfedor.Gofi1"
    readonly property string objectPath: "/com/nickfedor/Gofi1"

    property var snapshot: null
    property string lastJson: ""
    // The volume from before a mute, or 0 while not muted.
    property real unmuted: 0
    // Wall clock for the position. It ticks while the position advances.
    property double now: Date.now()

    readonly property bool running: watcher.registered
    readonly property var track: running && snapshot ? snapshot.track : null
    readonly property bool hasTrack: track !== null && track !== undefined
    readonly property bool playing: hasTrack && snapshot.status === "playing"
    readonly property bool canOpen: running && snapshot !== null && snapshot.canOpen
    readonly property bool canQuit: running && snapshot !== null && snapshot.canQuit
    readonly property string artUrl: hasTrack ? track.artUrl : ""
    // Whether the track has a length, which a radio stream has not.
    readonly property bool timed: durationMs > 0
    readonly property real volume: snapshot ? snapshot.volume : 0
    // A volume raised anywhere, such as in the TUI, ends the widget's mute.
    onVolumeChanged: {
        if (volume > 0) {
            unmuted = 0;
        }
    }
    readonly property bool shuffle: snapshot ? snapshot.shuffle : false
    readonly property string repeat: snapshot ? snapshot.repeat : "off"
    readonly property var upNext: hasTrack ? snapshot.upNext : []
    readonly property double durationMs: hasTrack ? snapshot.durationMs : 0
    readonly property double positionMs: {
        if (!hasTrack) {
            return 0;
        }
        const moved = snapshot.advancing ? Math.max(0, now - snapshot.atMs) : 0;
        const at = snapshot.positionMs + moved;
        return durationMs > 0 ? Math.min(at, durationMs) : at;
    }

    readonly property string albumLine: {
        if (!hasTrack) {
            return "";
        }
        // The year is text, as i18n would group its digits as a number's.
        const year = track.year > 0 ? String(track.year) : "";
        if (track.album !== "" && year !== "") {
            return i18nc("album · year", "%1 · %2", track.album, year);
        }
        return track.album !== "" ? track.album : year;
    }

    readonly property string idleText: running ? i18n("Nothing playing") : i18n("gofi isn’t running")

    readonly property string tooltipText: {
        if (!hasTrack) {
            return idleText;
        }
        return track.artist !== "" ? i18nc("title by artist", "%1\n%2", track.title, track.artist) : track.title;
    }

    // Clock time such as 2:07, or 1:02:03 past an hour.
    function clock(ms: real): string {
        const total = Math.max(0, Math.floor(ms / 1000));
        const hours = Math.floor(total / 3600);
        const minutes = Math.floor(total / 60) % 60;
        const seconds = String(total % 60).padStart(2, "0");
        if (hours > 0) {
            return hours + ":" + String(minutes).padStart(2, "0") + ":" + seconds;
        }
        return minutes + ":" + seconds;
    }

    function readSnapshot(props: var) {
        const raw = props.properties.Snapshot;
        // GetAll delivers a wrapped string and PropertiesChanged a plain one.
        const json = raw === undefined || raw === null ? "" : String(raw);
        if (json === "" || json === lastJson) {
            return;
        }
        try {
            const s = JSON.parse(json);
            if (s && s.v === 1) {
                lastJson = json;
                snapshot = s;
                now = Date.now();
            }
        } catch (e) {
            console.warn("gofi: unreadable snapshot", e);
        }
    }

    function call(member: string, args: var) {
        if (!running) {
            return;
        }
        DBus.SessionBus.asyncCall({ service: busName, path: objectPath, iface: busName, member: member, arguments: args },
            () => {}, reply => console.warn("gofi:", member, "failed:", reply.error.message));
    }

    function toggle() { call("Toggle", []); }
    function next() { call("Next", []); }
    function previous() { call("Previous", []); }
    function open() { call("Open", []); }
    function setPosition(ms: real) { call("SetPosition", [ms]); }
    // Sets the volume, which ends a mute.
    function setVolume(value: real) {
        unmuted = 0;
        call("SetVolume", [Math.max(0, Math.min(1, value))]);
    }

    // Mutes, or restores the volume from before the mute, as the TUI's m does.
    function toggleMute() {
        let target = 0;
        if (unmuted > 0) {
            target = unmuted;
            unmuted = 0;
        } else if (volume > 0) {
            unmuted = volume;
        }
        call("SetVolume", [target]);
    }
    function setShuffle(on: bool) { call("SetShuffle", [!!on]); }

    // Off, then all, then one, as the TUI cycles it.
    function cycleRepeat() {
        call("SetRepeat", [repeat === "off" ? "all" : repeat === "all" ? "one" : "off"]);
    }

    // A wheel notch is 120 units of angle, and each notch steps the volume by 5%.
    readonly property real wheelNotch: 120
    readonly property real volumeStep: 0.05
    property real wheelDelta: 0

    // Turns the volume up or down for a turn of the wheel, a notch at a time. It keeps what is
    // left of a notch for the next turn.
    function wheel(event: var) {
        wheelDelta += event.angleDelta.y !== 0 ? event.angleDelta.y : event.angleDelta.x;
        const notches = Math.trunc(wheelDelta / wheelNotch);
        if (notches !== 0) {
            wheelDelta -= notches * wheelNotch;
            stepVolume(notches * volumeStep);
        }
    }

    function quit() { call("Quit", []); }

    // Steps the volume by a share of the whole, such as 0.05 for a notch of the wheel.
    function stepVolume(by: real) {
        setVolume(Math.round((volume + by) * 100) / 100);
    }

    // A ping of gofi's name, which D-Bus answers by starting gofi serve.
    function start() {
        DBus.SessionBus.asyncCall({ service: busName, path: objectPath, iface: "org.freedesktop.DBus.Peer", member: "Ping" },
            () => {}, reply => console.warn("gofi: Start failed:", reply.error.message));
    }

    readonly property DBus.DBusServiceWatcher watcher: DBus.DBusServiceWatcher {
        busType: DBus.BusType.Session
        watchedService: gofi.busName
        onRegisteredChanged: {
            if (!registered) {
                gofi.snapshot = null;
                gofi.lastJson = "";
            }
        }
    }

    // The properties exist only while gofi owns its name, so nothing asks a name that would start
    // gofi.
    readonly property Instantiator properties: Instantiator {
        active: gofi.running
        delegate: DBus.Properties {
            id: props
            busType: DBus.BusType.Session
            service: gofi.busName
            path: gofi.objectPath
            iface: gofi.busName
            onPropertiesChanged: gofi.readSnapshot(props)
            onRefreshed: gofi.readSnapshot(props)
        }
        onObjectAdded: (index, object) => (object as DBus.Properties).updateAll()
    }

    readonly property Timer ticker: Timer {
        interval: 1000
        repeat: true
        running: gofi.hasTrack && gofi.snapshot.advancing
        onTriggered: gofi.now = Date.now()
    }
}
