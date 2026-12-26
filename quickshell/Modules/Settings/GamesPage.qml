pragma ComponentBehavior: Bound

import QtQuick
import qs.Common
import qs.DCommon.Settings
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets
import qs.Modules.Dialogs

SettingsPage {
    id: root

    property bool choosing: false
    // For the gamepad, which follows open dialogs.
    readonly property var dialog: migrating.item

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
            step: Theme.coverWidthStep
            showStops: true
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
        title: I18n.tr("Migrate")

        SettingsRow {
            clickable: true
            showChevron: true
            iconName: "drive_file_move"
            title: I18n.tr("Migrate games")
            subtitle: I18n.tr("After moving their folders, or to change their runner")
            keywords: "migrate move folder prefix runner relocate path"
            onClicked: migrating.get().start()
        }
    }

    OnDemand {
        id: migrating

        sourceComponent: MigrateDialog {}
    }
}
