// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import org.kde.kirigami as Kirigami
import org.kde.plasma.components as PlasmaComponents3

// The popup, and the widget itself on the desktop: gofi and Open gofi over the cover and the
// track, the progress bar, the controls and the volume, and Up next. With nothing playing it
// says so, and while gofi isn't running it offers Start gofi.
Item {
    id: full

    required property PlayerModel player

    readonly property real coverSide: Kirigami.Units.gridUnit * 7
    readonly property real padding: Kirigami.Units.largeSpacing

    implicitWidth: Kirigami.Units.gridUnit * 22
    implicitHeight: content.implicitHeight + padding * 2
    Layout.preferredWidth: implicitWidth
    Layout.minimumWidth: Kirigami.Units.gridUnit * 18
    Layout.minimumHeight: Kirigami.Units.gridUnit * 14
    Layout.preferredHeight: implicitHeight

    ColumnLayout {
        id: content

        anchors.fill: parent
        anchors.margins: full.padding
        spacing: Kirigami.Units.largeSpacing

        RowLayout {
            Layout.fillWidth: true

            Kirigami.Heading {
                Layout.fillWidth: true
                level: 4
                text: i18n("gofi")
                font.weight: Font.DemiBold
                textFormat: Text.PlainText
            }
            PlasmaComponents3.Button {
                visible: full.player.canOpen
                text: i18nc("@action:button", "Open gofi")
                onClicked: full.player.open()
            }
        }

        Kirigami.Separator {
            Layout.fillWidth: true
        }

        // Playing
        ColumnLayout {
            Layout.fillWidth: true
            visible: full.player.hasTrack
            spacing: Kirigami.Units.largeSpacing

            RowLayout {
                Layout.fillWidth: true
                spacing: Kirigami.Units.largeSpacing

                Cover {
                    Layout.preferredWidth: full.coverSide
                    Layout.preferredHeight: full.coverSide
                    Layout.alignment: Qt.AlignTop
                    source: full.player.hasTrack ? full.player.track.artUrl : ""
                }

                ColumnLayout {
                    Layout.fillWidth: true
                    Layout.alignment: Qt.AlignTop
                    spacing: Kirigami.Units.smallSpacing

                    Kirigami.Heading {
                        Layout.fillWidth: true
                        level: 3
                        text: full.player.hasTrack ? full.player.track.title : ""
                        textFormat: Text.PlainText
                        font.weight: Font.Bold
                        wrapMode: Text.Wrap
                        maximumLineCount: 2
                        elide: Text.ElideRight
                    }
                    PlasmaComponents3.Label {
                        Layout.fillWidth: true
                        visible: text !== ""
                        text: full.player.hasTrack ? full.player.track.artist : ""
                        textFormat: Text.PlainText
                        elide: Text.ElideRight
                    }
                    PlasmaComponents3.Label {
                        Layout.fillWidth: true
                        visible: text !== ""
                        text: full.player.albumLine
                        textFormat: Text.PlainText
                        elide: Text.ElideRight
                        color: Kirigami.Theme.disabledTextColor
                    }
                    PlasmaComponents3.Label {
                        Layout.fillWidth: true
                        Layout.topMargin: Kirigami.Units.smallSpacing
                        text: full.player.hasTrack ? full.player.track.source : ""
                        textFormat: Text.PlainText
                        elide: Text.ElideRight
                        font: Kirigami.Theme.smallFont
                        color: Kirigami.Theme.disabledTextColor
                    }
                }
            }

            RowLayout {
                Layout.fillWidth: true
                spacing: Kirigami.Units.smallSpacing

                PlasmaComponents3.Label {
                    text: full.player.clock(seek.pressed ? seek.value : full.player.positionMs)
                    textFormat: Text.PlainText
                    font: Kirigami.Theme.smallFont
                    color: Kirigami.Theme.disabledTextColor
                }
                PlasmaComponents3.Slider {
                    id: seek
                    Layout.fillWidth: true
                    enabled: full.player.durationMs > 0
                    from: 0
                    to: Math.max(full.player.durationMs, 1)
                    // Follows the position, but not while dragged.
                    Binding on value {
                        when: !seek.pressed
                        value: full.player.positionMs
                    }
                    onPressedChanged: {
                        if (!pressed) {
                            full.player.setPosition(value);
                        }
                    }
                }
                PlasmaComponents3.Label {
                    text: full.player.durationMs > 0 ? full.player.clock(full.player.durationMs) : ""
                    textFormat: Text.PlainText
                    font: Kirigami.Theme.smallFont
                    color: Kirigami.Theme.disabledTextColor
                }
            }

            RowLayout {
                Layout.fillWidth: true
                spacing: Kirigami.Units.smallSpacing

                PlasmaComponents3.ToolButton {
                    icon.name: "media-playlist-shuffle"
                    display: PlasmaComponents3.AbstractButton.IconOnly
                    text: i18nc("@action:button", "Shuffle")
                    checkable: true
                    checked: full.player.shuffle
                    onClicked: {
                        // The snapshot decides the checked state.
                        const on = checked;
                        checked = Qt.binding(() => full.player.shuffle);
                        full.player.setShuffle(on);
                    }
                    PlasmaComponents3.ToolTip.text: text
                    PlasmaComponents3.ToolTip.visible: hovered
                }
                PlasmaComponents3.ToolButton {
                    icon.name: "media-skip-backward"
                    display: PlasmaComponents3.AbstractButton.IconOnly
                    text: i18nc("@action:button", "Previous")
                    onClicked: full.player.previous()
                    PlasmaComponents3.ToolTip.text: text
                    PlasmaComponents3.ToolTip.visible: hovered
                }
                PlasmaComponents3.ToolButton {
                    icon.name: full.player.playing ? "media-playback-pause" : "media-playback-start"
                    icon.width: Kirigami.Units.iconSizes.medium
                    icon.height: Kirigami.Units.iconSizes.medium
                    display: PlasmaComponents3.AbstractButton.IconOnly
                    text: full.player.playing ? i18nc("@action:button", "Pause") : i18nc("@action:button", "Play")
                    onClicked: full.player.toggle()
                    PlasmaComponents3.ToolTip.text: text
                    PlasmaComponents3.ToolTip.visible: hovered
                }
                PlasmaComponents3.ToolButton {
                    icon.name: "media-skip-forward"
                    display: PlasmaComponents3.AbstractButton.IconOnly
                    text: i18nc("@action:button", "Next")
                    onClicked: full.player.next()
                    PlasmaComponents3.ToolTip.text: text
                    PlasmaComponents3.ToolTip.visible: hovered
                }
                PlasmaComponents3.ToolButton {
                    icon.name: full.player.repeat === "one" ? "media-playlist-repeat-song" : "media-playlist-repeat"
                    display: PlasmaComponents3.AbstractButton.IconOnly
                    text: full.player.repeat === "one" ? i18nc("@action:button", "Repeat one")
                        : full.player.repeat === "all" ? i18nc("@action:button", "Repeat all")
                        : i18nc("@action:button", "Repeat off")
                    checkable: true
                    checked: full.player.repeat !== "off"
                    onClicked: {
                        // The snapshot decides the checked state.
                        checked = Qt.binding(() => full.player.repeat !== "off");
                        full.player.cycleRepeat();
                    }
                    PlasmaComponents3.ToolTip.text: text
                    PlasmaComponents3.ToolTip.visible: hovered
                }
                Item {
                    Layout.fillWidth: true
                }
                PlasmaComponents3.ToolButton {
                    icon.name: full.player.volume <= 0 ? "audio-volume-muted"
                        : full.player.volume < 0.34 ? "audio-volume-low"
                        : full.player.volume < 0.67 ? "audio-volume-medium" : "audio-volume-high"
                    display: PlasmaComponents3.AbstractButton.IconOnly
                    text: full.player.volume <= 0 ? i18nc("@action:button", "Unmute") : i18nc("@action:button", "Mute")
                    onClicked: full.player.toggleMute()
                    PlasmaComponents3.ToolTip.text: text
                    PlasmaComponents3.ToolTip.visible: hovered
                }
                PlasmaComponents3.Slider {
                    id: volume
                    Layout.preferredWidth: Kirigami.Units.gridUnit * 6
                    from: 0
                    to: 1
                    stepSize: 0.01
                    Binding on value {
                        when: !volume.pressed
                        value: full.player.volume
                    }
                    onMoved: full.player.setVolume(value)
                }
            }

            Kirigami.Separator {
                Layout.fillWidth: true
                visible: full.player.upNext.length > 0
            }

            Kirigami.Heading {
                visible: full.player.upNext.length > 0
                level: 5
                text: i18n("Up next")
                font.weight: Font.DemiBold
                textFormat: Text.PlainText
            }

            Repeater {
                model: full.player.upNext.length

                delegate: ColumnLayout {
                    id: queued
                    required property int index
                    readonly property var entry: full.player.upNext[index] ?? ({ title: "", artist: "" })
                    Layout.fillWidth: true
                    spacing: 0

                    PlasmaComponents3.Label {
                        Layout.fillWidth: true
                        text: queued.entry.title
                        textFormat: Text.PlainText
                        elide: Text.ElideRight
                    }
                    PlasmaComponents3.Label {
                        Layout.fillWidth: true
                        visible: text !== ""
                        text: queued.entry.artist
                        textFormat: Text.PlainText
                        elide: Text.ElideRight
                        font: Kirigami.Theme.smallFont
                        color: Kirigami.Theme.disabledTextColor
                    }
                }
            }
        }

        // Nothing playing, or gofi isn't running
        ColumnLayout {
            Layout.fillWidth: true
            Layout.fillHeight: true
            visible: !full.player.hasTrack
            spacing: Kirigami.Units.largeSpacing

            Item {
                Layout.fillHeight: true
            }
            Kirigami.Icon {
                Layout.alignment: Qt.AlignHCenter
                Layout.preferredWidth: Kirigami.Units.iconSizes.huge
                Layout.preferredHeight: Kirigami.Units.iconSizes.huge
                source: "gofi"
            }
            PlasmaComponents3.Label {
                Layout.alignment: Qt.AlignHCenter
                text: full.player.idleText
                textFormat: Text.PlainText
                color: Kirigami.Theme.disabledTextColor
            }
            PlasmaComponents3.Button {
                Layout.alignment: Qt.AlignHCenter
                visible: !full.player.running
                text: i18nc("@action:button", "Start gofi")
                onClicked: full.player.start()
            }
            Item {
                Layout.fillHeight: true
            }
        }

        Item {
            Layout.fillHeight: true
            visible: full.player.hasTrack
        }
    }
}
