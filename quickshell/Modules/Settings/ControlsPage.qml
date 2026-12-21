pragma ComponentBehavior: Bound

import QtQuick
import qs.Common
import qs.DCommon.Settings
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

SettingsPage {
    SettingsCard {
        title: I18n.tr("Gamepad")

        ToggleRow {
            text: I18n.tr("Use a gamepad")
            description: Gamepad.connected ? Gamepad.pads.map(pad => pad.name).join(", ") : I18n.tr("No gamepad connected")
            keywords: "controller joystick xbox playstation nintendo"
            settingKey: "gamepad"
        }

        SettingsRow {
            readonly property var closed: Gamepad.pads.filter(pad => pad.closed).map(pad => pad.name)

            visible: closed.length > 0
            iconName: "warning"
            iconColor: Theme.error
            title: I18n.tr("Some games can't use %1").arg(closed.join(", "))
            subtitle: Gamepad.rulesPackage ? I18n.tr("Install %1, then reconnect it").arg(Gamepad.rulesPackage) : I18n.tr("Install udev rules for controllers, then reconnect it")
            keywords: "controller udev rules permissions steam-devices playstation nintendo"
        }

        Repeater {
            model: SettingsData.gamepad && Gamepad.connected ? [["accept", I18n.tr("Select")], ["back", I18n.tr("Back")], ["play", I18n.tr("Play")], ["menu", I18n.tr("Game options")], ["previous", I18n.tr("Previous tab")], ["next", I18n.tr("Next tab")], ["previousGroup", I18n.tr("Previous collection")], ["nextGroup", I18n.tr("Next collection")], ["search", I18n.tr("Search")], ["settings", I18n.tr("Settings")], ["more", I18n.tr("Menu")]] : []

            SettingsRow {
                id: button

                required property var modelData

                title: modelData[1]
                keywords: "gamepad controller button"

                PadButton {
                    anchors.verticalCenter: parent.verticalCenter
                    text: Gamepad.labels[button.modelData[0]]
                }
            }
        }
    }

    SettingsCard {
        title: I18n.tr("Keyboard shortcuts")

        Repeater {
            model: [[I18n.tr("Search games"), "Ctrl+F"], [I18n.tr("Switch view"), "Ctrl+1 – 4"], [I18n.tr("Open the selected game"), "Enter"], [I18n.tr("Go back"), "Esc"], [I18n.tr("Fullscreen"), "F11"], [I18n.tr("Close the window"), "Ctrl+Q"]]

            SettingsRow {
                id: shortcut

                required property var modelData

                title: modelData[0]
                keywords: "keyboard shortcut key " + modelData[1]

                DKeycap {
                    anchors.verticalCenter: parent.verticalCenter
                    text: shortcut.modelData[1]
                }
            }
        }
    }
}
