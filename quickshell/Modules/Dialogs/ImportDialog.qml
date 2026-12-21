pragma ComponentBehavior: Bound

import QtQuick
import qs.Common
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

OverlayDialog {
    id: root

    property var found: []
    property int known: 0
    property bool scanning: false
    property bool scanned: false
    property string failure: ""
    property var skipped: ({})
    property var chosenExec: ({})
    readonly property var selected: found.filter(item => !skipped[item.dir + item.exec])

    function start() {
        found = [];
        scanned = false;
        failure = "";
        folderField.text = SettingsData.gamesFolder;
        open();
        if (folderField.text)
            scan();
    }

    function scan() {
        scanning = true;
        failure = "";
        Backend.call("scan.folder", {
            "path": folderField.text.trim()
        }, result => {
            root.scanning = false;
            root.scanned = !result.error;
            root.failure = result.error || "";
            root.skipped = {};
            root.chosenExec = {};
            root.known = result.known || 0;
            root.found = result.found || [];
            if (!result.error)
                SettingsData.gamesFolder = folderField.text.trim();
        });
    }

    function toggle(item) {
        const key = item.dir + item.exec;
        const next = Object.assign({}, skipped);
        next[key] = !next[key];
        skipped = next;
    }

    function add() {
        const games = selected.map(item => {
            const exec = chosenExec[item.dir + item.exec] || item.exec;
            return {
                "name": item.name,
                "exec": exec,
                "dir": exec.slice(0, exec.lastIndexOf("/")),
                "icon": item.icon
            };
        });
        Games.call("games.import", {
            "games": games
        }, result => {
            root.close();
            if (result.failed.length > 0)
                ToastService.show(result.failed.join("\n"), {
                    "duration": 8000
                });
            else
                ToastService.info(result.added === 1 ? I18n.tr("Added 1 game") : I18n.tr("Added %1 games").arg(result.added));
        });
    }

    title: I18n.tr("Import games")
    supportingText: I18n.tr("Nothing is moved or changed. Check what starts each game before adding it.")
    maximumWidth: 680
    acceptEnabled: selected.length > 0

    PathField {
        id: folderField
        width: parent.width
        folder: true
        label: I18n.tr("Games folder")
        dialogTitle: I18n.tr("Choose your games folder")
        onPicked: root.scan()
        onEdited: root.scanned = false
    }

    DLoadingIndicator {
        anchors.horizontalCenter: parent.horizontalCenter
        visible: root.scanning
    }

    StyledText {
        width: parent.width
        visible: text !== ""
        text: {
            if (root.failure)
                return root.failure;
            if (!root.scanned)
                return "";
            if (root.found.length === 0)
                return root.known > 0 ? I18n.tr("Every game in this folder is already in your library.") : I18n.tr("No Linux games were found in this folder.");
            return root.known > 0 ? I18n.tr("%1 more already in your library").arg(root.known) : "";
        }
        color: root.failure ? Theme.error : Theme.surfaceVariantText
        wrapMode: Text.Wrap
    }

    DListView {
        id: list

        width: parent.width
        height: Math.min(contentHeight, 380)
        visible: root.found.length > 0
        clip: true
        spacing: Theme.groupedListGap
        model: root.found

        delegate: Rectangle {
            id: row

            required property var modelData
            required property int index
            readonly property string key: modelData.dir + modelData.exec
            readonly property bool picked: !root.skipped[key]

            function shorten(path) {
                return path.startsWith(modelData.dir + "/") ? path.slice(modelData.dir.length + 1) : path;
            }

            width: list.width
            height: Theme.listItemTwoLineHeight
            radius: Theme.groupedListInnerRadius
            color: Theme.floatingWindowNestedSurface

            DActionButton {
                id: check

                anchors.left: parent.left
                anchors.leftMargin: Theme.spacingS
                anchors.verticalCenter: parent.verticalCenter
                buttonSize: Theme.iconButtonSize
                iconFilled: row.picked
                iconName: row.picked ? "check_box" : "check_box_outline_blank"
                iconColor: row.picked ? Theme.primary : Theme.surfaceVariantText
                Accessible.name: row.modelData.name
                Accessible.checkable: true
                Accessible.checked: row.picked
                onClicked: root.toggle(row.modelData)
                onActiveFocusChanged: {
                    if (activeFocus)
                        list.positionViewAtIndex(row.index, ListView.Contain);
                }
            }

            StyledText {
                anchors.left: check.right
                anchors.right: launcher.left
                anchors.margins: Theme.spacingS
                anchors.verticalCenter: parent.verticalCenter
                text: row.modelData.name
                opacity: row.picked ? 1 : 0.6
                elide: Text.ElideRight
                wrapMode: Text.NoWrap
            }

            DDropdown {
                id: launcher

                anchors.right: parent.right
                anchors.rightMargin: Theme.spacingM
                anchors.verticalCenter: parent.verticalCenter
                dropdownWidth: Math.min(260, row.width * 0.45)
                enabled: row.picked && row.modelData.alternatives.length > 1
                options: row.modelData.alternatives.map(path => row.shorten(path))
                currentValue: row.shorten(root.chosenExec[row.key] || row.modelData.exec)
                onValueChanged: value => {
                    const next = Object.assign({}, root.chosenExec);
                    next[row.key] = row.modelData.alternatives.find(path => row.shorten(path) === value);
                    root.chosenExec = next;
                }
            }
        }
    }

    actions: [
        DButton {
            text: root.scanned ? (root.selected.length === 1 ? I18n.tr("Add 1 game") : I18n.tr("Add %1 games").arg(root.selected.length)) : I18n.tr("Look for games")
            enabled: root.scanned ? root.selected.length > 0 : folderField.text.trim() !== "" && !root.scanning
            onClicked: root.scanned ? root.add() : root.scan()
        }
    ]
}
