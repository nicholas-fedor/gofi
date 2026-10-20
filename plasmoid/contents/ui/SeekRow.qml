// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import org.kde.kirigami as Kirigami
import org.kde.plasma.components as PlasmaComponents3

// The elapsed time, the seek bar and the length. The times keep one width, so the bar never
// shifts as they change.
RowLayout {
    id: row

    required property PlayerModel player
    property color textColor: Kirigami.Theme.disabledTextColor

    spacing: Kirigami.Units.smallSpacing

    TextMetrics {
        id: widest
        font: Kirigami.Theme.smallFont
        text: "88:88"
    }

    PlasmaComponents3.Label {
        Layout.preferredWidth: Math.ceil(widest.advanceWidth)
        text: row.player.clock(seek.pressed ? seek.value : row.player.positionMs)
        textFormat: Text.PlainText
        font: Kirigami.Theme.smallFont
        color: row.textColor
    }
    PlasmaComponents3.Slider {
        id: seek
        Layout.fillWidth: true
        from: 0
        to: Math.max(row.player.durationMs, 1)
        // Follows the position, but not while dragged.
        Binding on value {
            when: !seek.pressed
            value: row.player.positionMs
        }
        onPressedChanged: {
            if (!pressed) {
                row.player.setPosition(value);
            }
        }
    }
    PlasmaComponents3.Label {
        Layout.preferredWidth: Math.ceil(widest.advanceWidth)
        horizontalAlignment: Text.AlignRight
        text: row.player.clock(row.player.durationMs)
        textFormat: Text.PlainText
        font: Kirigami.Theme.smallFont
        color: row.textColor
    }
}
