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
    // The path of the source that is shown, or nothing for the page that adds a folder.
    property string place: ""
    readonly property var source: sources.find(source => source.path === place) ?? null
    readonly property var shown: found.filter(item => item.place === place)
    readonly property var selected: shown.filter(item => !skipped[keyOf(item)])
    readonly property var logos: ({
            "lutris": ["lutris", "net.lutris.Lutris"],
            "steam": ["steam", "com.valvesoftware.Steam"],
            "heroic": ["com.heroicgameslauncher.hgl", "heroic"]
        })
    property bool scanning: false
    property string failure: ""
    property var skipped: ({})
    property var chosenExec: ({})
    // Windows games from another launcher can leave its Wine for the runner games here start with.
    property bool ownRunner: true
    readonly property bool bringsRunners: selected.some(item => item.game?.platform === "windows" && !!item.game.runner)

    function keyOf(item) {
        return item.game?.launcher || item.dir + item.exec;
    }

    function tabFor(source) {
        const launcher = Games.launcherNames[source.kind] ?? "";
        return {
            "key": source.path,
            "label": launcher || source.path.split("/").pop() || source.path,
            "detail": source.error ? I18n.tr("Can't be read") : source.new > 0 ? I18n.tr("%1 new").arg(source.new) : I18n.tr("Nothing new"),
            "icon": source.error ? "folder_off" : launcher ? "sports_esports" : "folder",
            "image": source.error ? "" : (logos[source.kind] ?? []).map(name => Paths.resolveIconPath(name)).find(path => path !== "") ?? "",
            "accented": source.new > 0,
            "failed": !!source.error
        };
    }

    // For the gamepad's shoulder buttons.
    function turnPage(delta) {
        const places = [...sources.map(source => source.path), ""];
        place = places[(places.indexOf(place) + delta + places.length) % places.length];
    }

    // Takes all of them, or none when all are taken.
    function toggleAll() {
        const all = selected.length === shown.length;
        const next = Object.assign({}, skipped);
        for (const item of shown)
            next[keyOf(item)] = all;
        skipped = next;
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
        startWith("");
    }

    // Looks through the saved folders, and this one too when it is given.
    function startWith(folder) {
        found = [];
        sources = [];
        place = "";
        failure = "";
        skipped = {};
        chosenExec = {};
        folderField.text = "";
        open();
        scan(folder);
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
            if (!root.source)
                root.place = (root.sources.find(source => source.new > 0) ?? root.sources[0])?.path ?? "";
            if (!added)
                return;
            const refused = result.sources.find(source => source.error && !saved.includes(source.path));
            if (refused) {
                root.failure = refused.error;
                return;
            }
            folderField.text = "";
            root.place = result.sources[result.sources.length - 1].path;
            for (const source of root.sources.filter(source => source.kind === "folder"))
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
            "games": games,
            "ownRunner": ownRunner
        }, result => {
            // The other sources are still to be looked at.
            const next = root.sources.find(source => source.new > 0 && source.path !== root.place);
            if (next) {
                root.place = next.path;
                root.scan("");
            } else {
                root.close();
            }
            if (result.failed.length > 0)
                ToastService.show(result.failed.join("\n"), {
                    "duration": 8000
                });
            else
                ToastService.info(result.added === 1 ? I18n.tr("Added 1 game") : I18n.tr("Added %1 games").arg(result.added));
        });
    }

    onOpened: Qt.callLater(focusStart)
    onScanningChanged: {
        if (!scanning)
            Qt.callLater(focusStart);
    }

    function focusStart() {
        if (place === "" && !scanning)
            folderField.forceActiveFocus();
    }

    title: I18n.tr("Import games")
    maximumWidth: 920
    acceptEnabled: selected.length > 0

    SidePanes {
        height: root.paneHeight
        current: root.place
        tabs: [...root.sources.map(source => root.tabFor(source)),
            {
                "key": "",
                "label": I18n.tr("Add a folder"),
                "detail": I18n.tr("Look for games in it"),
                "icon": "create_new_folder"
            }
        ]
        onPicked: key => {
            root.failure = "";
            root.place = key;
            root.focusStart();
        }

        DLoadingIndicator {
            anchors.centerIn: parent
            visible: root.scanning
        }

        Column {
            anchors.centerIn: parent
            width: Math.min(parent.width - Theme.spacingXL * 2, 460)
            spacing: Theme.spacingM
            visible: !root.scanning && (root.place === "" || root.shown.length === 0)

            DIcon {
                anchors.horizontalCenter: parent.horizontalCenter
                name: root.place === "" ? "create_new_folder" : root.source?.error ? "folder_off" : root.source?.known > 0 ? "task_alt" : "search_off"
                size: Theme.iconSizeLarge * 1.5
                color: root.source?.error ? Theme.error : Theme.primary
            }

            StyledText {
                width: parent.width
                horizontalAlignment: Text.AlignHCenter
                text: {
                    if (root.place === "")
                        return I18n.tr("Add a games folder");
                    if (root.source?.error)
                        return I18n.tr("This folder can't be read");
                    return root.source?.known > 0 ? I18n.tr("Everything here is in your library") : I18n.tr("No games found");
                }
                font.pixelSize: Theme.fontSizeLarge
                font.weight: Theme.fontWeightMedium
            }

            StyledText {
                width: parent.width
                horizontalAlignment: Text.AlignHCenter
                wrapMode: Text.Wrap
                text: {
                    if (root.place === "")
                        return I18n.tr("Each folder in it is taken for one game. Nothing is moved or changed.");
                    return root.source?.error ? Paths.shortenHome(root.place) + "\n" + I18n.tr("Is its drive connected?") : Paths.shortenHome(root.place);
                }
                color: Theme.surfaceVariantText
            }

            PathField {
                id: folderField
                width: parent.width
                visible: root.place === ""
                folder: true
                label: I18n.tr("Folder")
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

            DButton {
                anchors.horizontalCenter: parent.horizontalCenter
                visible: root.source?.playtime > 0
                variant: "tonal"
                iconName: "schedule"
                text: I18n.tr("Add %1 of playtime").arg(Games.duration(root.source?.playtime ?? 0))
                onClicked: root.addPlaytime(root.source)
            }
        }

        Item {
            id: header

            anchors.top: parent.top
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.margins: Theme.spacingM
            anchors.leftMargin: Theme.spacingL
            height: Theme.buttonHeightS
            visible: !root.scanning && root.shown.length > 0

            Column {
                anchors.left: parent.left
                anchors.right: headerButtons.left
                anchors.rightMargin: Theme.spacingM
                anchors.verticalCenter: parent.verticalCenter

                StyledText {
                    width: parent.width
                    text: root.source?.kind === "folder" ? Paths.shortenHome(root.place) : I18n.tr("Not in your library yet")
                    font.weight: Theme.fontWeightMedium
                    elide: Text.ElideMiddle
                    wrapMode: Text.NoWrap
                }

                StyledText {
                    width: parent.width
                    visible: root.source?.known > 0
                    text: I18n.tr("%1 others are already in your library").arg(root.source?.known ?? 0)
                    font.pixelSize: Theme.fontSizeSmall
                    color: Theme.surfaceVariantText
                    elide: Text.ElideRight
                    wrapMode: Text.NoWrap
                }
            }

            Row {
                id: headerButtons

                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                spacing: Theme.spacingXS

                DButton {
                    visible: root.source?.playtime > 0
                    variant: "tonal"
                    iconName: "schedule"
                    text: header.width > 560 ? I18n.tr("Add %1 of playtime").arg(Games.duration(root.source?.playtime ?? 0)) : Games.duration(root.source?.playtime ?? 0)
                    onClicked: root.addPlaytime(root.source)
                }

                TextButton {
                    text: root.selected.length === root.shown.length ? I18n.tr("Select none") : I18n.tr("Select all")
                    onClicked: root.toggleAll()
                }
            }
        }

        DToggle {
            id: runnerChoice

            anchors.top: header.bottom
            anchors.topMargin: visible ? Theme.spacingS : 0
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.leftMargin: Theme.spacingL
            anchors.rightMargin: Theme.spacingM
            visible: header.visible && root.bringsRunners
            height: visible ? implicitHeight : 0
            text: I18n.tr("Use the default runner for Windows games")
            description: I18n.tr("Instead of the Wine they ran with in their launcher")
            checked: root.ownRunner
            onToggled: checked => root.ownRunner = checked
        }

        DListView {
            id: list

            // Rows with a choice of files need the whole width.
            readonly property int columns: width > 560 && !root.shown.some(item => item.alternatives.length > 1) ? 2 : 1

            anchors.top: runnerChoice.bottom
            anchors.topMargin: Theme.spacingS
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            anchors.margins: Theme.spacingM
            visible: header.visible
            clip: true
            spacing: Theme.spacingXS
            cacheBuffer: 600
            model: Math.ceil(root.shown.length / columns)

            delegate: Row {
                id: line

                required property int index

                spacing: Theme.spacingXS

                Repeater {
                    model: list.columns

                    ImportGame {
                        required property int index
                        readonly property var item: root.shown[line.index * list.columns + index] ?? null
                        readonly property string key: item ? root.keyOf(item) : ""

                        width: (list.width - line.spacing * (list.columns - 1)) / list.columns
                        visible: item !== null
                        found: item ?? ({
                                "name": "",
                                "exec": "",
                                "dir": "",
                                "alternatives": []
                            })
                        picked: !root.skipped[key]
                        exec: root.chosenExec[key] || item?.exec || ""
                        onToggled: root.toggle(item)
                        onReached: list.positionViewAtIndex(line.index, ListView.Contain)
                        onExecChosen: path => root.chosenExec = Object.assign({}, root.chosenExec, {
                                [key]: path
                            })
                    }
                }
            }
        }
    }

    actions: [
        DButton {
            readonly property bool addsFolder: root.place === ""

            visible: addsFolder || root.shown.length > 0
            text: addsFolder ? I18n.tr("Add folder") : root.selected.length === 1 ? I18n.tr("Add 1 game") : I18n.tr("Add %1 games").arg(root.selected.length)
            enabled: !root.scanning && (addsFolder ? folderField.text.trim() !== "" : root.selected.length > 0)
            onClicked: addsFolder ? root.addFolder() : root.add()
        }
    ]
}
