pragma ComponentBehavior: Bound

import QtQuick
import qs.Common
import qs.DCommon.Settings
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

SettingsPage {
    id: root

    property bool choosing: false
    property bool backingUp: false
    // For the gamepad, which follows open dialogs.
    readonly property var dialog: restoring.item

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
            keywords: "layout grid covers banners icons list carousel"
            settingKey: "viewMode"
            choices: [["cover", I18n.tr("Covers")], ["banner", I18n.tr("Banners")], ["icon", I18n.tr("Icons")], ["list", I18n.tr("List")], ["carousel", I18n.tr("Carousel")]]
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
            minimum: Theme.coverWidthMin
            maximum: Theme.coverWidthMax
            unit: "px"
        }
    }

    function backUp() {
        backingUp = true;
        Games.call("dialog.open", {
            "title": I18n.tr("Save a backup"),
            "saveAs": "dux-games-backup-" + Qt.formatDate(new Date(), "yyyy-MM-dd") + ".zip"
        }, result => {
            if (!result.path)
                return;
            root.backingUp = true;
            Games.call("backup.create", {
                "path": result.path
            }, () => ToastService.info(I18n.tr("Saved to %1").arg(Paths.shortenHome(result.path))), () => root.backingUp = false);
        }, () => root.backingUp = false);
    }

    function pickBackup() {
        backingUp = true;
        Games.call("dialog.open", {
            "title": I18n.tr("Choose a backup")
        }, result => {
            if (result.path)
                restoring.get().ask(result.path);
        }, () => root.backingUp = false);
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
        title: I18n.tr("Backup")

        SettingsRow {
            clickable: !root.backingUp
            showChevron: true
            iconName: "backup"
            title: I18n.tr("Back up")
            subtitle: I18n.tr("Games, collections, artwork, settings and backups of saves, in one file")
            keywords: "backup save export library"
            onClicked: root.backUp()
        }

        SettingsRow {
            clickable: !root.backingUp
            showChevron: true
            iconName: "settings_backup_restore"
            title: I18n.tr("Restore a backup")
            subtitle: I18n.tr("Game files, prefixes and Proton builds are not in it")
            keywords: "backup restore import library"
            onClicked: root.pickBackup()
        }
    }

    SettingsCard {
        title: I18n.tr("Game saves")

        ToggleRow {
            text: I18n.tr("Back up saves when a game ends")
            description: I18n.tr("For games Dux Games starts itself, from PCGamingWiki's save locations")
            keywords: "saves backup automatic ludusavi"
            settingKey: "backUpSaves"
        }

        SliderRow {
            text: I18n.tr("Backups kept for each game")
            keywords: "saves backup keep"
            settingKey: "savesKept"
            minimum: 1
            maximum: 20
            unit: ""
        }
    }

    OnDemand {
        id: restoring

        sourceComponent: ConfirmDialog {
            property string path: ""

            function ask(file) {
                path = file;
                open();
            }

            title: I18n.tr("Restore this backup?")
            message: I18n.tr("Your games, collections, artwork and settings are replaced with the backup's.")
            confirmText: I18n.tr("Restore")
            onConfirmed: Games.call("backup.restore", {
                "path": path
            }, result => ToastService.info(result.games === 1 ? I18n.tr("Restored 1 game") : I18n.tr("Restored %1 games").arg(result.games)))
        }
    }
}
