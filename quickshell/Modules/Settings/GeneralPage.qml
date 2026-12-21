pragma ComponentBehavior: Bound

import QtQuick
import qs.Common
import qs.DCommon.Settings
import qs.DCommon.Widgets
import qs.Services

SettingsPage {
    id: root

    property bool choosing: false

    function chooseFolder() {
        choosing = true;
        Games.call("dialog.open", {
            "title": I18n.tr("Choose a games folder"),
            "dir": SettingsData.gamesFolders[0] ?? "",
            "folder": true
        }, result => {
            if (result.path)
                SettingsData.addGamesFolder(result.path);
        }, () => root.choosing = false);
    }

    SettingsCard {
        title: I18n.tr("Library")

        OptionDropdownRow {
            text: I18n.tr("View")
            keywords: "layout grid covers banners icons carousel"
            settingKey: "viewMode"
            choices: [["cover", I18n.tr("Covers")], ["banner", I18n.tr("Banners")], ["icon", I18n.tr("Icons")], ["carousel", I18n.tr("Carousel")]]
        }

        OptionDropdownRow {
            text: I18n.tr("Sort by")
            keywords: "order sorting"
            settingKey: "sortBy"
            choices: [["name", I18n.tr("Name")], ["recent", I18n.tr("Last played")], ["playtime", I18n.tr("Playtime")], ["added", I18n.tr("Recently added")]]
        }

        SliderRow {
            text: I18n.tr("Artwork size")
            description: I18n.tr("Applies to every view")
            keywords: "cover tile zoom scale"
            settingKey: "coverWidth"
            minimum: 120
            maximum: 280
            unit: "px"
        }
    }

    SettingsCard {
        title: I18n.tr("Games folders")

        Repeater {
            model: SettingsData.gamesFolders

            SettingsRow {
                id: folder

                required property string modelData

                iconName: "folder"
                title: Paths.shortenHome(modelData)
                keywords: "games folder directory import path location"

                DActionButton {
                    anchors.verticalCenter: parent.verticalCenter
                    buttonSize: Theme.iconButtonSize
                    iconName: "close"
                    tooltipText: I18n.tr("Remove folder")
                    onClicked: SettingsData.removeGamesFolder(folder.modelData)
                }
            }
        }

        SettingsRow {
            clickable: !root.choosing
            showChevron: true
            iconName: "create_new_folder"
            title: I18n.tr("Add a folder")
            subtitle: I18n.tr("Import games looks through these folders")
            keywords: "games folder directory import path location"
            onClicked: root.chooseFolder()
        }
    }

    SettingsCard {
        title: I18n.tr("Default locations")

        LocationRow {
            title: I18n.tr("Installed games")
            iconName: "install_desktop"
            settingKey: "installDir"
            usual: SettingsData.usualInstallDir
        }

        LocationRow {
            title: I18n.tr("Windows prefixes")
            iconName: "folder_special"
            settingKey: "prefixesDir"
            usual: Paths.dataDir + "/prefixes"
        }

        LocationRow {
            title: I18n.tr("Proton builds")
            iconName: "deployed_code"
            settingKey: "runnersDir"
            usual: Paths.dataDir + "/runners"
        }
    }

    SettingsCard {
        title: I18n.tr("Window")

        ToggleRow {
            text: I18n.tr("Open in fullscreen")
            description: I18n.tr("F11 toggles fullscreen")
            keywords: "full screen start launch maximize"
            settingKey: "startFullscreen"
        }

        OptionGroupRow {
            text: I18n.tr("When a game starts")
            keywords: "close minimize background launch hide tray"
            settingKey: "onLaunch"
            options: [["stay", I18n.tr("Keep open")], ["tray", I18n.tr("Close to tray")]]
        }

        ToggleRow {
            visible: SettingsData.onLaunch === "tray"
            text: I18n.tr("Reopen after the game")
            keywords: "return restore window tray"
            settingKey: "reopenAfterGame"
        }

        OptionGroupRow {
            text: I18n.tr("Tray icon")
            description: SettingsData.trayIcon === "always" ? I18n.tr("Stays in the tray when closed") : ""
            keywords: "system tray background status icon close minimize"
            settingKey: "trayIcon"
            options: [["playing", I18n.tr("In game")], ["always", I18n.tr("Always")], ["never", I18n.tr("Never")]]
        }
    }

    SettingsCard {
        title: I18n.tr("Logs")

        ToggleRow {
            text: I18n.tr("Save game logs")
            description: I18n.tr("Keeps the last 10 runs of each game")
            keywords: "log output error crash debug logging"
            settingKey: "saveLogs"
        }
    }

    SettingsCard {
        title: I18n.tr("Gamepad")

        ToggleRow {
            text: I18n.tr("Use a gamepad")
            description: Gamepad.connected ? Gamepad.pads.map(pad => pad.name).join(", ") : I18n.tr("No gamepad connected")
            keywords: "controller joystick xbox playstation nintendo"
            settingKey: "gamepad"
        }

        Repeater {
            model: SettingsData.gamepad && Gamepad.connected ? [["accept", I18n.tr("Select")], ["back", I18n.tr("Back")], ["play", I18n.tr("Play")], ["menu", I18n.tr("Game options")], ["previous", I18n.tr("Previous tab")], ["next", I18n.tr("Next tab")], ["previousGroup", I18n.tr("Previous collection")], ["nextGroup", I18n.tr("Next collection")], ["settings", I18n.tr("Settings")], ["more", I18n.tr("Menu")]] : []

            SettingsRow {
                id: button

                required property var modelData

                title: modelData[1]
                keywords: "gamepad controller button"

                DKeycap {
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
