pragma ComponentBehavior: Bound

import QtQuick
import qs.Common
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

// What the gamepad's buttons do here.
Rectangle {
    id: root

    // Pairs of an action and its name.
    property var hints: []

    implicitWidth: row.width + Theme.spacingL * 2
    implicitHeight: Theme.buttonHeightS
    radius: height / 2
    color: Theme.withAlpha(Theme.hostSurface, 0.7)

    Row {
        id: row

        anchors.centerIn: parent
        spacing: Theme.spacingL

        Repeater {
            model: root.hints

            Row {
                id: hint

                required property var modelData

                anchors.verticalCenter: parent.verticalCenter
                spacing: Theme.spacingXS

                PadButton {
                    anchors.verticalCenter: parent.verticalCenter
                    text: hint.modelData[0]
                }

                StyledText {
                    anchors.verticalCenter: parent.verticalCenter
                    text: hint.modelData[1]
                    font.pixelSize: Theme.fontSizeSmall
                }
            }
        }
    }
}
