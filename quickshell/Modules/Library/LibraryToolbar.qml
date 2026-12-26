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
    // Empty for every game. Only there to choose while the library has both kinds.
    property string platform: ""
    property bool canChoosePlatform: false
    property alias searchText: search.text
    // How many games a search goes through.
    property int gameCount: 0
    // Whether the bar with the chosen game can show, which the button then shows and hides.
    property bool canShowDetails: false
    property bool detailsShown: false
    readonly property var downloadsPopup: downloadsMenu.item
    // The space between the search and the buttons.
    readonly property real room: width - actions.width - search.x - search.width - Theme.spacingL * 2
    readonly property real middle: x + search.x + search.width + (width - actions.width - search.x - search.width) / 2

    signal appMenuRequested
    signal detailsToggled
    signal leaveRequested
    signal searchEnded
    signal searchAccepted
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
        id: menuButton

        anchors.left: parent.left
        anchors.verticalCenter: parent.verticalCenter
        buttonSize: Theme.iconButtonSize
        iconName: "menu"
        tooltipText: I18n.tr("Menu")
        Accessible.name: tooltipText
        onClicked: root.appMenuRequested()
    }

    DSearchField {
        id: search

        readonly property int padDoneKey: Qt.Key_Down

        anchors.left: menuButton.right
        anchors.leftMargin: Theme.spacingXS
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
            button: "search"
            tint: Theme.surfaceVariantText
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
            visible: root.canShowDetails
            buttonSize: Theme.iconButtonSize
            focusPolicy: Qt.TabFocus
            iconName: root.detailsShown ? "bottom_panel_close" : "bottom_panel_open"
            iconColor: Theme.surfaceVariantText
            tooltipText: root.detailsShown ? I18n.tr("Hide details (F9)") : I18n.tr("Show details (F9)")
            Accessible.name: tooltipText
            onClicked: root.detailsToggled()
        }

        DActionButton {
            id: viewButton

            anchors.verticalCenter: parent.verticalCenter
            buttonSize: Theme.iconButtonSize
            iconName: root.view.icon
            iconColor: root.platform ? Theme.primary : Theme.surfaceVariantText
            tooltipText: I18n.tr("View and sort")
            Accessible.name: tooltipText
            onClicked: viewMenu.get().openAt(0, height)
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
            id: menu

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
                        menu.close();
                        root.leaveRequested();
                    }
                }
            }

            DMenuDivider {}

            Repeater {
                model: [["name", I18n.tr("Sort by name")], ["recent", I18n.tr("Sort by last played")], ["playtime", I18n.tr("Sort by playtime")], ["added", I18n.tr("Sort by recently added")]]

                MenuAction {
                    required property var modelData

                    text: modelData[1]
                    checked: SettingsData.sortBy === modelData[0]
                    onClicked: {
                        SettingsData.sortBy = modelData[0];
                        menu.close();
                    }
                }
            }

            DMenuDivider {
                visible: root.canChoosePlatform
            }

            Repeater {
                model: root.canChoosePlatform ? [["", I18n.tr("Linux and Windows")], ["linux", I18n.tr("Only Linux")], ["windows", I18n.tr("Only Windows")]] : []

                MenuAction {
                    required property var modelData

                    text: modelData[1]
                    checked: root.platform === modelData[0]
                    onClicked: {
                        root.platformChosen(modelData[0]);
                        menu.close();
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
