// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import org.kde.kirigami as Kirigami
import org.kde.plasma.components as PlasmaComponents3

// Up next shows the heading and as many of the following tracks as rows allows.
ColumnLayout {
    id: list

    required property PlayerModel player
    property int rows: 3
    property color textColor: Kirigami.Theme.textColor
    property color softColor: Kirigami.Theme.disabledTextColor

    readonly property int shown: Math.min(rows, player.upNext.length)

    visible: shown > 0
    spacing: Kirigami.Units.smallSpacing

    PlasmaComponents3.Label {
        color: list.textColor
        text: i18n("Up next")
        textFormat: Text.PlainText
        font.weight: Font.Bold
    }

    // Keyed by count, so the rows survive changes of what they show.
    Repeater {
        model: list.shown

        delegate: ColumnLayout {
            id: queued
            required property int index
            readonly property var entry: list.player.upNext[index] ?? ({ title: "", artist: "" })
            Layout.fillWidth: true
            spacing: 0

            PlasmaComponents3.Label {
                color: list.textColor
                Layout.fillWidth: true
                text: queued.entry.title
                textFormat: Text.PlainText
                elide: Text.ElideRight
                maximumLineCount: 1
            }
            PlasmaComponents3.Label {
                Layout.fillWidth: true
                visible: text !== ""
                text: queued.entry.artist
                textFormat: Text.PlainText
                elide: Text.ElideRight
                maximumLineCount: 1
                font: Kirigami.Theme.smallFont
                color: list.softColor
            }
        }
    }
}
