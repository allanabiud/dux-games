pragma ComponentBehavior: Bound

import QtQuick
import qs.Common
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

// The search and the buttons above the library.
Item {
    id: root

    required property var views
    required property var view
    property bool canShowHidden: false
    property bool canShowSidebar: false
    property bool showingHidden: false
    // Empty for every game. Only there to choose while the library has both kinds.
    property string platform: ""
    property bool canChoosePlatform: false
    property alias searchText: search.text
    // How many games a search goes through.
    property int gameCount: 0
    readonly property var downloadsPopup: downloadsMenu.item
    // The space between the search and the buttons.
    readonly property real room: width - actions.width - search.x - search.width - Theme.spacingL * 2
    readonly property real middle: x + search.x + search.width + (width - actions.width - search.x - search.width) / 2

    signal hiddenToggled
    signal leaveRequested
    signal searchEnded
    signal searchAccepted
    signal settingsRequested
    signal importRequested
    signal installRequested
    signal addRequested(string platform)
    signal platformChosen(string platform)

    function focusSearch() {
        search.forceActiveFocus();
        search.selectAll();
    }

    // The field that types sits inside the search field, which is no focus scope of its own.
    function searchFocused() {
        for (let item = root.Window.activeFocusItem; item; item = item.parent) {
            if (item === search)
                return true;
        }
        return false;
    }

    height: Theme.fieldHeightLarge

    DActionButton {
        id: sidebarButton

        anchors.left: parent.left
        anchors.verticalCenter: parent.verticalCenter
        visible: root.canShowSidebar
        buttonSize: Theme.iconButtonSize
        iconName: "menu"
        iconColor: SettingsData.librarySidebar ? Theme.primary : Theme.surfaceVariantText
        tooltipText: SettingsData.librarySidebar ? I18n.tr("Hide the sidebar") : I18n.tr("Show the sidebar")
        Accessible.name: tooltipText
        onClicked: SettingsData.set("librarySidebar", !SettingsData.librarySidebar)
    }

    DSearchField {
        id: search

        readonly property int padDoneKey: Qt.Key_Down

        anchors.left: sidebarButton.visible ? sidebarButton.right : parent.left
        anchors.leftMargin: sidebarButton.visible ? Theme.spacingXS : 0
        anchors.verticalCenter: parent.verticalCenter
        width: Math.min(360, root.width - actions.width - x - Theme.spacingM)
        placeholderText: root.gameCount === 0 ? I18n.tr("Search games") : root.gameCount === 1 ? I18n.tr("Search 1 game") : I18n.tr("Search %1 games").arg(root.gameCount)
        keyForwardTargets: []
        Keys.onDownPressed: root.leaveRequested()
        Keys.onEscapePressed: root.searchEnded()
        onAccepted: root.searchAccepted()

        PadButton {
            anchors.right: parent.right
            anchors.rightMargin: Theme.spacingM
            anchors.verticalCenter: parent.verticalCenter
            visible: Gamepad.hinting && search.text === ""
            text: Gamepad.labels.search
        }
    }

    Row {
        id: actions

        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter
        spacing: Theme.spacingXS

        DActionButton {
            id: downloadsButton

            anchors.verticalCenter: parent.verticalCenter
            visible: Downloads.names.length > 0
            buttonSize: Theme.iconButtonSize
            iconName: Downloads.working.length > 0 ? "download" : "pause"
            iconSize: Theme.iconSizeSmall
            tooltipText: I18n.tr("Downloads")
            Accessible.name: tooltipText
            onClicked: downloadsMenu.get().openAt(0, height)

            DRingGauge {
                anchors.fill: parent
                anchors.margins: Theme.spacingXS
                strokeWidth: Theme.spacingXXS
                value: Downloads.progress
                ringColor: Downloads.working.length > 0 ? Theme.primary : Theme.outline
            }
        }

        DActionButton {
            anchors.verticalCenter: parent.verticalCenter
            visible: root.canShowHidden
            buttonSize: Theme.iconButtonSize
            iconName: root.showingHidden ? "visibility" : "visibility_off"
            tooltipText: root.showingHidden ? I18n.tr("Show the library") : I18n.tr("Show hidden games")
            onClicked: root.hiddenToggled()
        }

        DActionButton {
            id: viewButton

            anchors.verticalCenter: parent.verticalCenter
            buttonSize: Theme.iconButtonSize
            iconName: root.view.icon
            tooltipText: I18n.tr("View")
            onClicked: viewMenu.get().openAt(0, height)
        }

        DActionButton {
            id: sortButton

            anchors.verticalCenter: parent.verticalCenter
            buttonSize: Theme.iconButtonSize
            iconName: "sort"
            iconColor: root.platform ? Theme.primary : Theme.surfaceVariantText
            tooltipText: root.canChoosePlatform ? I18n.tr("Sort and filter") : I18n.tr("Sort")
            onClicked: sortMenu.get().openAt(0, height)
        }

        DActionButton {
            anchors.verticalCenter: parent.verticalCenter
            buttonSize: Theme.iconButtonSize
            iconName: "settings"
            tooltipText: I18n.tr("Settings")
            onClicked: root.settingsRequested()
        }

        DButton {
            id: addButton

            anchors.verticalCenter: parent.verticalCenter
            text: I18n.tr("Add")
            iconName: "add"
            onClicked: addMenu.get().openAt(0, height)
        }
    }

    OnDemand {
        id: downloadsMenu

        sourceComponent: DownloadsMenu {
            parent: downloadsButton
        }
    }

    OnDemand {
        id: viewMenu

        sourceComponent: DMenu {
            parent: viewButton

            Repeater {
                model: root.views

                MenuAction {
                    required property var modelData
                    required property int index

                    text: modelData.label
                    iconName: modelData.icon
                    shortcutText: "Ctrl+" + (index + 1)
                    checked: root.view === modelData
                    onClicked: {
                        SettingsData.viewMode = modelData.key;
                        viewMenu.item.close();
                        root.leaveRequested();
                    }
                }
            }
        }
    }

    OnDemand {
        id: sortMenu

        sourceComponent: DMenu {
            parent: sortButton

            Repeater {
                model: [
                    {
                        "key": "name",
                        "label": I18n.tr("Name")
                    },
                    {
                        "key": "recent",
                        "label": I18n.tr("Last played")
                    },
                    {
                        "key": "playtime",
                        "label": I18n.tr("Playtime")
                    },
                    {
                        "key": "added",
                        "label": I18n.tr("Recently added")
                    }
                ]

                MenuAction {
                    required property var modelData

                    text: modelData.label
                    checked: SettingsData.sortBy === modelData.key
                    onClicked: {
                        SettingsData.sortBy = modelData.key;
                        sortMenu.item.close();
                    }
                }
            }

            DMenuDivider {
                visible: root.canChoosePlatform
            }

            Repeater {
                model: root.canChoosePlatform ? [["", I18n.tr("All games")], ["linux", I18n.tr("Linux")], ["windows", I18n.tr("Windows")]] : []

                MenuAction {
                    required property var modelData

                    text: modelData[1]
                    checked: root.platform === modelData[0]
                    onClicked: {
                        root.platformChosen(modelData[0]);
                        sortMenu.item.close();
                    }
                }
            }
        }
    }

    OnDemand {
        id: addMenu

        sourceComponent: DMenu {
            parent: addButton

            MenuAction {
                text: I18n.tr("Linux game")
                logo: "\uf17c"
                onClicked: {
                    addMenu.item.close();
                    root.addRequested("");
                }
            }

            MenuAction {
                text: I18n.tr("Windows game")
                logo: "\uf17a"
                onClicked: {
                    addMenu.item.close();
                    root.addRequested("windows");
                }
            }

            MenuAction {
                text: I18n.tr("Game installer")
                iconName: "install_desktop"
                onClicked: {
                    addMenu.item.close();
                    root.installRequested();
                }
            }

            DMenuDivider {}

            MenuAction {
                text: I18n.tr("Import games")
                iconName: "create_new_folder"
                onClicked: {
                    addMenu.item.close();
                    root.importRequested();
                }
            }
        }
    }
}
