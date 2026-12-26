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

        Repeater {
            model: SettingsData.gamepad && Gamepad.connected ? [["accept", I18n.tr("Select")], ["back", I18n.tr("Back")], ["play", I18n.tr("Play")], ["menu", I18n.tr("Game options")], ["previous", I18n.tr("Previous tab")], ["next", I18n.tr("Next tab")], ["previousGroup", I18n.tr("Previous view")], ["nextGroup", I18n.tr("Next view")], ["search", I18n.tr("Search")], ["settings", I18n.tr("Settings")], ["more", I18n.tr("Menu")]] : []

            SettingsRow {
                id: button

                required property var modelData

                title: modelData[1]
                keywords: "gamepad controller button"

                PadButton {
                    anchors.verticalCenter: parent.verticalCenter
                    button: button.modelData[0]
                }
            }
        }
    }

    SettingsCard {
        title: I18n.tr("Keyboard shortcuts")

        Repeater {
            model: [[I18n.tr("Search games"), "Ctrl+F"], [I18n.tr("Switch view"), "Ctrl+1 – 5"], [I18n.tr("Artwork size"), "Ctrl+ + −"], [I18n.tr("Move between parts of the window"), "Tab"], [I18n.tr("Show the selected game, then play it"), "Enter"], [I18n.tr("Edit the selected game"), "F2"], [I18n.tr("Remove the selected game"), I18n.tr("Del")], [I18n.tr("Show or hide the game's details"), "F9"], [I18n.tr("Go back"), "Esc"], [I18n.tr("Fullscreen"), "F11"], [I18n.tr("Close the window"), "Ctrl+Q"]]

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
