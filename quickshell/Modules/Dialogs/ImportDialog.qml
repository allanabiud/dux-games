pragma ComponentBehavior: Bound

import QtQuick
import qs.Common
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

OverlayDialog {
    id: root

    property var found: []
    property var sources: []
    property bool scanning: false
    property string failure: ""
    property var skipped: ({})
    property var chosenExec: ({})
    readonly property var selected: found.filter(item => !skipped[keyOf(item)])

    function keyOf(item) {
        return item.game?.launcher || item.dir + item.exec;
    }

    function addPlaytime(source) {
        Games.call("import.playtime", {
            "kind": source.kind,
            "path": source.path
        }, result => {
            root.sources = root.sources.map(other => other.path === source.path ? Object.assign({}, other, {
                "playtime": 0
            }) : other);
            ToastService.info(I18n.tr("Added %1 of playtime").arg(Games.duration(result.added)));
        });
    }

    function start() {
        found = [];
        sources = [];
        failure = "";
        skipped = {};
        chosenExec = {};
        folderField.text = "";
        open();
        scan("");
    }

    function addFolder() {
        const path = folderField.text.trim();
        if (path !== "" && !scanning)
            scan(path);
    }

    // A new folder is only kept when it can be read.
    function scan(added) {
        const saved = [...SettingsData.gamesFolders];
        scanning = true;
        failure = "";
        Backend.call("import.scan", {
            "folders": added ? [...saved, added] : saved
        }, result => {
            root.scanning = false;
            if (result.error) {
                root.failure = result.error;
                return;
            }
            root.found = result.found;
            root.sources = result.sources.filter(source => !source.error || saved.includes(source.path));
            if (!added)
                return;
            const refused = result.sources.find(source => source.error && !saved.includes(source.path));
            if (refused) {
                root.failure = refused.error;
                return;
            }
            folderField.text = "";
            for (const source of root.sources)
                SettingsData.addGamesFolder(source.path);
        });
    }

    function toggle(item) {
        const key = keyOf(item);
        const next = Object.assign({}, skipped);
        next[key] = !next[key];
        skipped = next;
    }

    function add() {
        const games = selected.map(item => {
            if (item.game)
                return Object.assign({
                    "from": item.source
                }, item.game);
            const exec = chosenExec[keyOf(item)] || item.exec;
            return {
                "name": item.name,
                "exec": exec,
                "dir": exec === item.exec && item.workDir || exec.slice(0, exec.lastIndexOf("/")),
                "args": exec === item.exec && item.args || "",
                "platform": item.platform || "",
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
        label: I18n.tr("Add a games folder")
        dialogTitle: I18n.tr("Choose a games folder")
        startDir: SettingsData.gamesFolders[0] ?? ""
        onPicked: root.addFolder()
        onAccepted: root.addFolder()
    }

    StyledText {
        width: parent.width
        visible: root.failure !== ""
        text: root.failure
        color: Theme.error
        wrapMode: Text.Wrap
    }

    Column {
        width: parent.width
        spacing: Theme.spacingS
        visible: root.sources.length > 0

        Repeater {
            model: root.sources

            ImportSource {
                required property var modelData

                width: parent.width
                source: modelData
                busy: root.scanning
                onPlaytimeRequested: root.addPlaytime(modelData)
            }
        }
    }

    DLoadingIndicator {
        anchors.horizontalCenter: parent.horizontalCenter
        visible: root.scanning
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
            readonly property string key: root.keyOf(modelData)
            readonly property string launcher: Games.launcherName(modelData.game)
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

            PlatformLogo {
                id: logo

                anchors.left: check.right
                anchors.leftMargin: Theme.spacingS
                anchors.verticalCenter: parent.verticalCenter
                width: Theme.iconSizeMedium
                horizontalAlignment: Text.AlignHCenter
                visible: row.launcher === ""
                game: row.modelData
                color: Theme.surfaceVariantText
                opacity: row.picked ? 1 : 0.6
            }

            StyledText {
                anchors.left: logo.right
                anchors.right: row.modelData.game ? origin.left : launcher.left
                anchors.margins: Theme.spacingS
                anchors.verticalCenter: parent.verticalCenter
                text: row.modelData.name
                opacity: row.picked ? 1 : 0.6
                elide: Text.ElideRight
                wrapMode: Text.NoWrap
            }

            StyledText {
                id: origin

                anchors.right: parent.right
                anchors.rightMargin: Theme.spacingL
                anchors.verticalCenter: parent.verticalCenter
                visible: !!row.modelData.game
                text: row.launcher ? I18n.tr("Starts through %1").arg(row.launcher) : Games.launcherNames[row.modelData.source] ?? ""
                color: Theme.surfaceVariantText
                font.pixelSize: Theme.fontSizeSmall
                wrapMode: Text.NoWrap
            }

            DDropdown {
                id: launcher

                anchors.right: parent.right
                anchors.rightMargin: Theme.spacingM
                anchors.verticalCenter: parent.verticalCenter
                dropdownWidth: Math.min(260, row.width * 0.45)
                visible: !row.modelData.game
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
            readonly property bool addsFolder: folderField.text.trim() !== ""

            text: addsFolder ? I18n.tr("Add folder") : root.selected.length === 1 ? I18n.tr("Add 1 game") : I18n.tr("Add %1 games").arg(root.selected.length)
            enabled: !root.scanning && (addsFolder || root.selected.length > 0)
            onClicked: addsFolder ? root.addFolder() : root.add()
        }
    ]
}
