// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import org.kde.kirigami as Kirigami
import org.kde.plasma.components as PlasmaComponents3

// Landscape: the cover at the full height less the padding, at most 45% of the width, and the
// details beside it, with the seek and transport rows at their foot. Large adds Up next and the
// volume.
Item {
    id: wide

    required property PlayerModel player
    property bool large: false
    property color textColor: Kirigami.Theme.textColor
    property color softColor: Kirigami.Theme.disabledTextColor

    readonly property real padding: Kirigami.Units.largeSpacing + Kirigami.Units.smallSpacing
    // Short landscapes drop the album and source lines, then the seek row.
    readonly property bool roomy: height >= Kirigami.Units.gridUnit * 10
    readonly property bool seekable: player.timed && height >= Kirigami.Units.gridUnit * 8

    Cover {
        id: cover
        x: wide.padding
        y: wide.padding
        width: Math.min(wide.height - 2 * wide.padding, Math.round(wide.width * 0.45))
        height: width
        radius: Kirigami.Units.cornerRadius + 1
        source: wide.player.artUrl
        clickable: wide.player.canOpen
        onClicked: wide.player.open()
    }

    ColumnLayout {
        id: details
        anchors.left: cover.right
        anchors.leftMargin: Kirigami.Units.largeSpacing * 2
        anchors.right: parent.right
        anchors.rightMargin: Kirigami.Units.largeSpacing * 2
        anchors.top: parent.top
        anchors.topMargin: wide.padding
        anchors.bottom: parent.bottom
        anchors.bottomMargin: wide.padding - Kirigami.Units.smallSpacing
        spacing: 0

        Kirigami.Heading {
            color: wide.textColor
            Layout.fillWidth: true
            level: 2
            text: wide.player.track ? wide.player.track.title : ""
            textFormat: Text.PlainText
            font.weight: Font.Bold
            elide: Text.ElideRight
            maximumLineCount: 1
        }
        PlasmaComponents3.Label {
            color: wide.textColor
            Layout.fillWidth: true
            visible: text !== ""
            text: wide.player.track ? wide.player.track.artist : ""
            textFormat: Text.PlainText
            elide: Text.ElideRight
            maximumLineCount: 1
        }
        PlasmaComponents3.Label {
            Layout.fillWidth: true
            visible: wide.roomy && text !== ""
            text: wide.player.albumLine
            textFormat: Text.PlainText
            color: wide.softColor
            elide: Text.ElideRight
            maximumLineCount: 1
        }
        PlasmaComponents3.Label {
            Layout.fillWidth: true
            Layout.topMargin: Kirigami.Units.smallSpacing
            visible: wide.roomy
            text: wide.player.track ? wide.player.track.source : ""
            textFormat: Text.PlainText
            font: Kirigami.Theme.smallFont
            color: wide.softColor
            elide: Text.ElideRight
            maximumLineCount: 1
        }
        UpNext {
            Layout.fillWidth: true
            Layout.topMargin: Kirigami.Units.largeSpacing * 2
            visible: wide.large && shown > 0
            player: wide.player
            softColor: wide.softColor
        }
        Item {
            Layout.fillHeight: true
        }
        SeekRow {
            Layout.fillWidth: true
            visible: wide.seekable
            player: wide.player
            textColor: wide.softColor
        }
        RowLayout {
            Layout.fillWidth: true

            Item {
                Layout.fillWidth: true
            }
            Transport {
                player: wide.player
                iconColor: wide.textColor
                full: details.width >= Kirigami.Units.gridUnit * 10.5
            }
            Item {
                Layout.fillWidth: true
            }
            PlasmaComponents3.ToolButton {
                visible: wide.large
                icon.name: wide.player.volume <= 0 ? "audio-volume-muted"
                    : wide.player.volume < 0.34 ? "audio-volume-low"
                    : wide.player.volume < 0.67 ? "audio-volume-medium" : "audio-volume-high"
                icon.color: wide.textColor
                display: PlasmaComponents3.AbstractButton.IconOnly
                text: wide.player.volume <= 0 ? i18nc("@action:button", "Unmute") : i18nc("@action:button", "Mute")
                onClicked: wide.player.toggleMute()
                PlasmaComponents3.ToolTip.text: text
                PlasmaComponents3.ToolTip.visible: hovered
            }
            PlasmaComponents3.Slider {
                id: volume
                visible: wide.large
                Layout.preferredWidth: Kirigami.Units.gridUnit * 5
                from: 0
                to: 1
                stepSize: 0.01
                Binding on value {
                    when: !volume.pressed
                    value: wide.player.volume
                }
                onMoved: wide.player.setVolume(value)
            }
        }
    }
}
