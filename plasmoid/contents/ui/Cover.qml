// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

pragma ComponentBehavior: Bound

import QtQuick
import org.kde.kirigami as Kirigami

// The current track's cover, or gofi's icon when no file holds it.
Item {
    id: cover

    property string source: ""

    Image {
        id: art
        anchors.fill: parent
        source: cover.source
        fillMode: Image.PreserveAspectCrop
        asynchronous: true
        smooth: true
        sourceSize.width: width * Screen.devicePixelRatio
        sourceSize.height: height * Screen.devicePixelRatio
        visible: status === Image.Ready
    }

    Kirigami.Icon {
        anchors.fill: parent
        source: "gofi"
        visible: art.status !== Image.Ready
    }
}
