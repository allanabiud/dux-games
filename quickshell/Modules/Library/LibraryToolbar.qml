pragma ComponentBehavior: Bound

import QtQuick
import qs.Common
import qs.DCommon.Widgets
import qs.Widgets

// The search and the buttons above the library.
Item {
    id: root

    required property var views
    required property var view
    property bool canShowHidden: false
    property bool showingHidden: false
    property alias searchText: search.text
    // The space between the search and the buttons.
    readonly property real room: width - actions.width - search.width - Theme.spacingL * 2
    readonly property real middle: x + search.width + (width - actions.width - search.width) / 2

    signal hiddenToggled
    signal leaveRequested
    signal searchEnded
    signal searchAccepted
    signal settingsRequested
    signal importRequested
    signal addRequested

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

    DSearchField {
        id: search

        anchors.left: parent.left
        anchors.verticalCenter: parent.verticalCenter
        width: Math.min(360, root.width - actions.width - Theme.spacingM)
        placeholderText: I18n.tr("Search games")
        keyForwardTargets: []
        Keys.onDownPressed: root.leaveRequested()
        Keys.onEscapePressed: root.searchEnded()
        onAccepted: root.searchAccepted()
    }

    Row {
        id: actions

        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter
        spacing: Theme.spacingXS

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
            tooltipText: I18n.tr("Sort")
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
        }
    }

    OnDemand {
        id: addMenu

        sourceComponent: DMenu {
            parent: addButton

            MenuAction {
                text: I18n.tr("Import a folder of games")
                iconName: "create_new_folder"
                onClicked: {
                    addMenu.item.close();
                    root.importRequested();
                }
            }

            MenuAction {
                text: I18n.tr("Add one game")
                iconName: "stadia_controller"
                onClicked: {
                    addMenu.item.close();
                    root.addRequested();
                }
            }
        }
    }
}
