// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

pragma ComponentBehavior: Bound

import QtQuick
import QtQml.Models
import org.kde.plasma.workspace.dbus as DBus

// Owns the D-Bus connection to gofi and turns what it says into what the views show. Every view
// binds to this object only. gofi's player is its MPRIS object, which the widget reads through
// gofi's own name, beside gofi's extension, which adds what MPRIS lacks: what plays next and where
// the position stands. It talks to gofi only while gofi owns its name, so the widget never starts
// gofi on its own: only Start gofi does.
QtObject {
    id: gofi

    readonly property string busName: "com.nickfedor.Gofi1"
    readonly property string objectPath: "/org/mpris/MediaPlayer2"
    readonly property string rootIface: "org.mpris.MediaPlayer2"
    readonly property string playerIface: "org.mpris.MediaPlayer2.Player"
    readonly property string propertiesIface: "org.freedesktop.DBus.Properties"

    // What each interface last said, by property name.
    property var root: ({})
    property var playerProps: ({})
    property var extension: ({})
    // The volume from before a mute, or 0 while not muted.
    property real unmuted: 0
    // Wall clock for the position. It ticks while the position advances.
    property double now: Date.now()

    readonly property bool running: watcher.registered
    readonly property var metadata: playerProps.Metadata ?? ({})
    readonly property string trackId: String(plain(metadata["mpris:trackid"]) ?? "")
    readonly property var track: {
        if (!running || trackId === "") {
            return null;
        }
        const artists = plain(metadata["xesam:artist"]) ?? [];
        // xesam:contentCreated holds the year alone, or a date that starts with it.
        const year = parseInt(String(plain(metadata["xesam:contentCreated"]) ?? "").slice(0, 4), 10);
        return {
            title: String(plain(metadata["xesam:title"]) ?? ""),
            artist: artists.length > 0 ? String(plain(artists[0])) : "",
            album: String(plain(metadata["xesam:album"]) ?? ""),
            artUrl: String(plain(metadata["mpris:artUrl"]) ?? ""),
            year: isNaN(year) ? 0 : year
        };
    }
    readonly property bool hasTrack: track !== null
    readonly property bool playing: hasTrack && playerProps.PlaybackStatus === "Playing"
    readonly property bool canOpen: running && root.CanRaise === true
    readonly property bool canQuit: running && root.CanQuit === true
    readonly property string artUrl: hasTrack ? track.artUrl : ""
    // Whether the track has a length, which a radio stream has not.
    readonly property bool timed: durationMs > 0
    readonly property real volume: Number(playerProps.Volume ?? 0)
    // A volume raised anywhere, such as in the TUI, ends the widget's mute.
    onVolumeChanged: {
        if (volume > 0) {
            unmuted = 0;
        }
    }
    readonly property bool shuffle: playerProps.Shuffle === true
    // The repeat mode, as the TUI names it: off, all or one.
    readonly property string repeat: {
        switch (playerProps.LoopStatus) {
        case "Playlist":
            return "all";
        case "Track":
            return "one";
        default:
            return "off";
        }
    }
    readonly property var upNext: {
        if (!hasTrack) {
            return [];
        }
        const titles = extension.UpNextTitles ?? [];
        const artists = extension.UpNextArtists ?? [];
        return titles.map((title, i) => ({ title: String(plain(title)), artist: String(plain(artists[i]) ?? "") }));
    }
    readonly property bool advancing: extension.Advancing === true
    readonly property double durationMs: hasTrack ? Number(plain(metadata["mpris:length"]) ?? 0) / 1000 : 0
    // The position moves on from where the extension anchors it while it advances.
    readonly property double positionMs: {
        if (!hasTrack) {
            return 0;
        }
        const anchorMs = Number(extension.AnchorPosition ?? 0) / 1000;
        const moved = advancing ? Math.max(0, now - Number(extension.AnchorTime ?? 0) / 1000) : 0;
        const at = anchorMs + moved;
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

    // Calls a method of gofi's player while gofi runs. signature types the arguments, or is "" for
    // none.
    function call(iface: string, member: string, args: var, signature: string) {
        if (!running) {
            return;
        }
        DBus.SessionBus.asyncCall({ service: busName, path: objectPath, iface: iface, member: member, arguments: args,
                signature: signature }, () => {}, reply => console.warn("gofi:", member, "failed:", reply.error.message));
    }

    // Sets a property of the MPRIS player, as Properties.Set takes it.
    function setPlayer(name: string, value: var) {
        call(propertiesIface, "Set", [new DBus.string(playerIface), new DBus.string(name), new DBus.variant(value)],
            "(ssv)");
    }

    function toggle() { call(playerIface, "PlayPause", [], ""); }
    function next() { call(playerIface, "Next", [], ""); }
    function previous() { call(playerIface, "Previous", [], ""); }
    function open() { call(rootIface, "Raise", [], ""); }
    function quit() { call(rootIface, "Quit", [], ""); }
    // Moves the current track to ms, which MPRIS takes in microseconds of the track it names.
    function setPosition(ms: real) {
        if (trackId === "") {
            return;
        }
        call(playerIface, "SetPosition", [new DBus.objectPath(trackId), new DBus.int64(Math.round(ms * 1000))], "(ox)");
    }
    // Sets the volume, which ends a mute.
    function setVolume(value: real) {
        unmuted = 0;
        setPlayer("Volume", new DBus.double(Math.max(0, Math.min(1, value))));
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
        setPlayer("Volume", new DBus.double(target));
    }
    function setShuffle(on: bool) { setPlayer("Shuffle", new DBus.bool(!!on)); }

    // Off, then all, then one, as the TUI cycles it.
    function cycleRepeat() {
        setPlayer("LoopStatus", new DBus.string(repeat === "off" ? "Playlist" : repeat === "all" ? "Track" : "None"));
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

    // Steps the volume by a share of the whole, such as 0.05 for a notch of the wheel.
    function stepVolume(by: real) {
        setVolume(Math.round((volume + by) * 100) / 100);
    }

    // A ping of gofi's name, which D-Bus answers by starting gofi serve.
    function start() {
        DBus.SessionBus.asyncCall({ service: busName, path: objectPath, iface: "org.freedesktop.DBus.Peer", member: "Ping" },
            () => {}, reply => console.warn("gofi: Start failed:", reply.error.message));
    }

    // Returns a value as JavaScript has it. Some replies wrap a value in an object that holds it
    // as its value, as a GetAll wraps a string.
    function plain(value: var): var {
        if (value !== null && value !== undefined && typeof value === "object" && !Array.isArray(value)
                && value.value !== undefined) {
            return value.value;
        }
        return value;
    }

    // Takes in what one interface says now, the properties the widget reads by name.
    function read(iface: string, props: var) {
        const said = props.properties;
        if (iface === rootIface) {
            root = { CanRaise: plain(said.CanRaise) === true, CanQuit: plain(said.CanQuit) === true };
        } else if (iface === playerIface) {
            playerProps = {
                PlaybackStatus: String(plain(said.PlaybackStatus) ?? ""),
                Metadata: plain(said.Metadata) ?? {},
                Volume: Number(plain(said.Volume) ?? 0),
                Shuffle: plain(said.Shuffle) === true,
                LoopStatus: String(plain(said.LoopStatus) ?? "")
            };
        } else {
            extension = {
                UpNextTitles: plain(said.UpNextTitles) ?? [],
                UpNextArtists: plain(said.UpNextArtists) ?? [],
                Advancing: plain(said.Advancing) === true,
                AnchorPosition: Number(plain(said.AnchorPosition) ?? 0),
                AnchorTime: Number(plain(said.AnchorTime) ?? 0)
            };
            now = Date.now();
        }
    }

    readonly property DBus.DBusServiceWatcher watcher: DBus.DBusServiceWatcher {
        busType: DBus.BusType.Session
        watchedService: gofi.busName
        onRegisteredChanged: {
            if (!registered) {
                gofi.root = {};
                gofi.playerProps = {};
                gofi.extension = {};
            }
        }
    }

    // The properties exist only while gofi owns its name, so nothing asks a name that would start
    // gofi. One follows each interface the widget reads. A change signal hands the map its values
    // as D-Bus sent them, so a dictionary such as Metadata arrives undecoded. Each change is
    // therefore read again with GetAll, which decodes every value, and only that is taken in.
    readonly property Instantiator properties: Instantiator {
        active: gofi.running
        model: [gofi.rootIface, gofi.playerIface, gofi.busName]
        delegate: DBus.Properties {
            id: props
            required property string modelData
            // Whether a GetAll is under way, whose own change signal asks for nothing more.
            property bool refreshing: false
            busType: DBus.BusType.Session
            service: gofi.busName
            path: gofi.objectPath
            iface: modelData
            onPropertiesChanged: {
                if (!refreshing) {
                    refreshing = true;
                    updateAll();
                }
            }
            onRefreshed: {
                refreshing = false;
                gofi.read(modelData, props);
            }
            Component.onCompleted: {
                refreshing = true;
                updateAll();
            }
        }
    }

    readonly property Timer ticker: Timer {
        interval: 1000
        repeat: true
        running: gofi.hasTrack && gofi.advancing
        onTriggered: gofi.now = Date.now()
    }
}
