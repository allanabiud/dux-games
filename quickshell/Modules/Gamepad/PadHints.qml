pragma ComponentBehavior: Bound

import QtQuick
import qs.Common
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

// What the gamepad's buttons do here, along the bottom of the window: the menu on the left, the rest on the right.
Rectangle {
    id: root

    // Pairs of a button, or a list of them, and what it does.
    property var hints: []
    property bool showsMenu: true
    property bool inSettings: false

    implicitHeight: Theme.iconSize + Theme.spacingM * 2
    color: Theme.withAlpha(Theme.hostSurface, 0.92)

    Rectangle {
        anchors.top: parent.top
        width: parent.width
        height: Theme.outlineWidth
        color: Theme.outlineVariant
    }

    // Presses on the bar go nowhere else.
    MouseArea {
        anchors.fill: parent
    }

    Row {
        anchors.left: parent.left
        anchors.leftMargin: Theme.spacingXL
        anchors.verticalCenter: parent.verticalCenter
        visible: root.showsMenu
        spacing: Theme.spacingXL

        Hint {
            buttons: ["more"]
            label: I18n.tr("Menu")
        }

        Hint {
            buttons: ["settings"]
            label: root.inSettings ? I18n.tr("Leave settings") : I18n.tr("Settings")
        }
    }

    Row {
        anchors.right: parent.right
        anchors.rightMargin: Theme.spacingXL
        anchors.verticalCenter: parent.verticalCenter
        spacing: Theme.spacingXL

        Repeater {
            model: root.hints

            Hint {
                required property var modelData

                buttons: typeof modelData[0] === "string" ? [modelData[0]] : modelData[0]
                label: modelData[1]
            }
        }
    }

    component Hint: Row {
        id: hint

        property var buttons: []
        property string label: ""

        spacing: Theme.spacingS

        Row {
            anchors.verticalCenter: parent.verticalCenter

            Repeater {
                model: hint.buttons

                PadButton {
                    required property string modelData

                    button: modelData
                }
            }
        }

        StyledText {
            anchors.verticalCenter: parent.verticalCenter
            text: hint.label
            font.pixelSize: Theme.fontSizeMedium
        }
    }
}
