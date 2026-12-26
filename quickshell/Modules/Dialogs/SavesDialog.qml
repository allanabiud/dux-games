pragma ComponentBehavior: Bound

import QtQuick
import qs.Common
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

// Where a game keeps its saves, its backups of them, and putting one back.
OverlayDialog {
    id: root

    property var game: null
    property var report: null
    property bool loading: false
    // The list of save locations is downloaded the first time.
    property bool downloading: false
    property bool working: false
    property string failure: ""
    property string notice: ""
    // Picking the game's entry in the list of save locations, when the one found is wrong.
    property alias confirming: confirming
    property bool choosing: false
    property var names: []
    readonly property var backups: report?.backups ?? []
    property int chosenIndex: 0
    readonly property var chosenBackup: backups[Math.min(chosenIndex, backups.length - 1)] ?? null
    readonly property bool onBackup: contentItem.Window.activeFocusItem?.parent === backupList
    // The gamepad's buttons while a backup is chosen; MainWindow shows them in the hints.
    readonly property var padHints: onBackup ? [["accept", I18n.tr("Put back")], ["menu", I18n.tr("Delete")], ["settings", I18n.tr("Back up now")], ["back", I18n.tr("Close")]] : [["accept", I18n.tr("Select")], ["settings", I18n.tr("Back up now")], ["back", I18n.tr("Close")]]
    readonly property alias confirmItem: confirming.item

    function show(target) {
        game = target;
        report = null;
        failure = "";
        notice = "";
        choosing = false;
        chosenIndex = 0;
        open();
        load();
    }

    function load() {
        const id = game.id;
        loading = true;
        Backend.call("saves.status", {}, result => root.downloading = root.loading && result.ready === false);
        Backend.call("saves.find", {
            "id": id
        }, result => {
            if (id !== root.game?.id)
                return;
            root.loading = false;
            root.downloading = false;
            root.failure = result.error || "";
            root.report = result.error ? null : result;
        });
    }

    function backUp() {
        working = true;
        notice = "";
        Backend.call("saves.backup", {
            "id": game.id
        }, result => {
            root.working = false;
            root.failure = result.error || "";
            if (!result.error)
                root.notice = result.made ? I18n.tr("Backed up") : I18n.tr("Nothing changed since the last backup");
            root.load();
        });
    }

    function putBack(backup) {
        working = true;
        notice = "";
        Backend.call("saves.restore", {
            "id": game.id,
            "file": backup.file
        }, result => {
            root.working = false;
            root.failure = result.error || "";
            if (!result.error)
                root.notice = I18n.tr("The saves of %1 are back").arg(root.when(backup.created));
            root.load();
        });
    }

    function askPutBack(backup) {
        confirming.get().ask(I18n.tr("Put these saves back?"), I18n.tr("The saves of %1 replace the ones there now, which are backed up first.").arg(when(backup.created)), I18n.tr("Put back"), false, () => root.putBack(backup));
    }

    function askDelete(backup) {
        confirming.get().ask(I18n.tr("Delete this backup?"), I18n.tr("The saves of %1").arg(when(backup.created)), I18n.tr("Delete"), true, () => Backend.call("saves.delete", {
                "id": root.game.id,
                "file": backup.file
            }, result => {
                root.failure = result.error || "";
                root.load();
            }));
    }

    // The manifest's match is not used when the folders added by hand are the only places looked in.
    readonly property bool canBackUp: !loading && !working && (report?.files.length ?? 0) > 0
    readonly property bool ownFolders: (report?.folders.length ?? 0) > 0 && !report.covered

    // Where the places it looks in come from.
    function source() {
        const added = (report?.folders.length ?? 0) > 0;
        switch (true) {
        case report?.covered === true && added:
            return ["public", I18n.tr("PCGamingWiki and your folders")];
        case report?.covered === true:
            return ["public", I18n.tr("PCGamingWiki")];
        case added:
            return ["folder", report.folders.length === 1 ? I18n.tr("Your folder") : I18n.tr("Your folders")];
        }
        return ["help", I18n.tr("Not known")];
    }

    function matchedBy() {
        switch (report?.by) {
        case "gog":
            return I18n.tr("Matched by its GOG ID");
        case "folder":
            return I18n.tr("Matched by its folder name");
        case "name":
            return I18n.tr("Matched by its name");
        case "choice":
            return I18n.tr("Chosen by you");
        }
        return "";
    }

    function wikiUrl() {
        return "https://www.pcgamingwiki.com/wiki/" + encodeURIComponent(report.entry.replace(/ /g, "_"));
    }

    function addFolder() {
        Games.call("dialog.open", {
            "title": I18n.tr("Choose the folder of its saves"),
            "dir": report?.start ?? "",
            "folder": true
        }, result => {
            if (!result.path)
                return;
            Backend.call("saves.addFolder", {
                "id": root.game.id,
                "path": result.path
            }, added => {
                root.failure = added.error || "";
                root.load();
            });
        });
    }

    function removeFolder(folder) {
        Backend.call("saves.removeFolder", {
            "id": game.id,
            "folder": folder.logical
        }, result => {
            root.failure = result.error || "";
            root.load();
        });
    }

    function search(text) {
        Backend.call("saves.search", {
            "query": text
        }, result => {
            if (text === searchField.text.trim())
                root.names = result.names || [];
        });
    }

    function choose(entry) {
        Backend.call("saves.choose", {
            "id": game.id,
            "entry": entry
        }, result => {
            root.failure = result.error || "";
            root.choosing = false;
            root.load();
        });
    }

    function startChoosing() {
        choosing = true;
        names = [];
        searchField.text = report?.entry || game.name;
        searchField.forceActiveFocus();
        search(searchField.text.trim());
    }

    function when(created) {
        return Games.dateTime(created);
    }

    function size(bytes) {
        return bytes >= 1e6 ? Downloads.size(bytes) : I18n.tr("%1 KB").arg(Math.max(1, Math.round(bytes / 1e3)));
    }

    function filesAndSize(files, bytes) {
        return (files === 1 ? I18n.tr("1 file, %1") : I18n.tr("%1 files, %2").arg(files)).arg(size(bytes));
    }

    function describe() {
        if (downloading)
            return I18n.tr("Downloading the list of save locations…");
        if (loading)
            return I18n.tr("Looking for saves…");
        if (!report)
            return "";
        if (report.waiting)
            return I18n.tr("Its prefix is made when it first starts, and its saves are found then.");
        const added = report.folders.length > 0;
        if (!report.covered && !added)
            return report.entry === "" ? I18n.tr("Where this game saves is not known. Add the folder of its saves.") : Games.isWindows(game) ? I18n.tr("Known as %1, but not where it saves on Windows. Add the folder of its saves.").arg(report.entry) : I18n.tr("Known as %1, but not where it saves on Linux. Add the folder of its saves.").arg(report.entry);
        if (report.files.length === 0)
            return I18n.tr("No saves on this computer yet.");
        const found = filesAndSize(report.files.length, report.bytes);
        return report.covered ? I18n.tr("Known as %1: %2.").arg(report.entry).arg(found) : found + ".";
    }

    // Only the backups made after playing or automatically give way to newer ones.
    function rotates(kind) {
        return kind === "" || kind === "play" || kind === "auto";
    }

    // Y deletes the chosen backup and Start makes one.
    function padAction(action) {
        switch (action) {
        case "menu":
            if (!onBackup || !chosenBackup)
                return false;
            askDelete(chosenBackup);
            return true;
        case "settings":
            if (choosing || !canBackUp)
                return false;
            backUp();
            return true;
        }
        return false;
    }

    // Why a backup was made, as the backend records it.
    function kindLabel(kind) {
        switch (kind) {
        case "you":
            return I18n.tr("By you");
        case "restore":
            return I18n.tr("Before putting one back");
        case "prefix":
            return I18n.tr("Before deleting the prefix");
        case "auto":
            return I18n.tr("Automatic backup");
        }
        return I18n.tr("After playing");
    }

    title: game ? I18n.tr("Saves of %1").arg(game.name) : I18n.tr("Saves")
    maximumWidth: 820
    cancelText: I18n.tr("Close")

    component Heading: Item {
        id: heading

        property string text: ""
        property string note: ""
        default property alias trailing: trailingRow.data

        width: parent?.width ?? 0
        height: Math.max(headingText.implicitHeight, trailingRow.implicitHeight)
        Accessible.role: Accessible.Heading
        Accessible.name: text

        Column {
            id: headingText

            anchors.left: parent.left
            anchors.right: trailingRow.left
            anchors.rightMargin: Theme.spacingM
            anchors.verticalCenter: parent.verticalCenter
            spacing: Theme.spacingXXS

            StyledText {
                width: parent.width
                text: heading.text
                font.weight: Theme.fontWeightMedium
                color: Theme.primary
            }

            StyledText {
                width: parent.width
                visible: heading.note !== ""
                text: heading.note
                font.pixelSize: Theme.fontSizeSmall
                color: Theme.surfaceVariantText
                wrapMode: Text.Wrap
            }
        }

        Row {
            id: trailingRow

            anchors.right: parent.right
            anchors.verticalCenter: parent.verticalCenter
            spacing: Theme.spacingXS
        }
    }

    Row {
        width: parent.width
        visible: !root.choosing && !root.loading && root.report !== null && !root.report.waiting
        spacing: Theme.spacingS

        DDetailChip {
            anchors.verticalCenter: parent.verticalCenter
            value: root.source()[1]
            leading: DIcon {
                name: root.source()[0]
                size: Theme.iconSizeSmall
                color: Theme.primary
            }
        }

        StyledText {
            anchors.verticalCenter: parent.verticalCenter
            visible: root.report?.covered === true
            text: root.matchedBy()
            font.pixelSize: Theme.fontSizeSmall
            color: Theme.surfaceVariantText
        }

        TextButton {
            anchors.verticalCenter: parent.verticalCenter
            visible: root.report?.covered === true
            text: I18n.tr("Open its page")
            onClicked: Qt.openUrlExternally(root.wikiUrl())
        }

        TextButton {
            anchors.verticalCenter: parent.verticalCenter
            visible: !root.ownFolders
            text: I18n.tr("Not this game?")
            onClicked: root.startChoosing()
        }
    }

    StyledText {
        width: parent.width
        visible: text !== "" && !root.choosing
        text: root.describe()
        wrapMode: Text.Wrap
    }

    StyledText {
        width: parent.width
        visible: text !== ""
        text: root.failure || root.notice
        color: root.failure ? Theme.error : Theme.primary
        wrapMode: Text.Wrap
    }

    Heading {
        visible: !root.choosing && root.report !== null && !root.report.waiting
        text: I18n.tr("Where its saves are")

        TextButton {
            text: I18n.tr("Add a folder")
            iconName: "add"
            onClicked: root.addFolder()
        }
    }

    Column {
        width: parent.width
        visible: !root.choosing && root.report !== null && !root.report.waiting
        spacing: Theme.groupedListGap

        Repeater {
            model: root.choosing ? [] : root.report?.where ?? []

            Rectangle {
                id: placeRow

                required property var modelData
                readonly property var added: root.report?.folders.find(folder => folder.path === modelData.path) ?? null

                width: parent.width
                height: Theme.listItemTwoLineHeight
                radius: Theme.groupedListInnerRadius
                color: Theme.floatingWindowNestedSurface
                Accessible.role: Accessible.ListItem
                Accessible.name: modelData.path

                DIcon {
                    id: placeIcon

                    anchors.left: parent.left
                    anchors.leftMargin: Theme.spacingM
                    anchors.verticalCenter: parent.verticalCenter
                    name: placeRow.added ? "create_new_folder" : "folder"
                    size: Theme.iconSizeMedium
                    color: placeRow.modelData.files > 0 ? Theme.primary : Theme.surfaceVariantText
                }

                Column {
                    anchors.left: placeIcon.right
                    anchors.leftMargin: Theme.spacingM
                    anchors.right: placeButtons.left
                    anchors.rightMargin: Theme.spacingS
                    anchors.verticalCenter: parent.verticalCenter

                    StyledText {
                        width: parent.width
                        text: Paths.shortenHome(placeRow.modelData.path)
                        elide: Text.ElideMiddle
                        wrapMode: Text.NoWrap
                    }

                    StyledText {
                        width: parent.width
                        text: (placeRow.modelData.files > 0 ? I18n.tr("Now: %1").arg(root.filesAndSize(placeRow.modelData.files, placeRow.modelData.bytes)) : placeRow.modelData.exists ? I18n.tr("No saves in it") : I18n.tr("Not there")) + (placeRow.added ? " · " + I18n.tr("Added by you") : "")
                        font.pixelSize: Theme.fontSizeSmall
                        color: Theme.surfaceVariantText
                        elide: Text.ElideRight
                        wrapMode: Text.NoWrap
                    }
                }

                Row {
                    id: placeButtons

                    anchors.right: parent.right
                    anchors.rightMargin: Theme.spacingS
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: Theme.spacingXS

                    DActionButton {
                        visible: placeRow.modelData.exists
                        iconName: "folder_open"
                        tooltipText: I18n.tr("Open folder")
                        Accessible.name: tooltipText
                        onClicked: Qt.openUrlExternally(Paths.fileUrl(placeRow.modelData.path))
                    }

                    DActionButton {
                        visible: placeRow.added !== null
                        iconName: "close"
                        tooltipText: I18n.tr("Stop backing up this folder")
                        Accessible.name: tooltipText
                        onClicked: root.removeFolder(placeRow.added)
                    }
                }
            }
        }
    }

    StyledText {
        width: parent.width
        visible: root.report?.registry === true && !root.choosing
        text: I18n.tr("Some of its data is in the registry, which is not backed up.")
        font.pixelSize: Theme.fontSizeSmall
        color: Theme.surfaceVariantText
        wrapMode: Text.Wrap
    }

    Rectangle {
        width: parent.width
        height: 1
        visible: !root.choosing && root.report !== null && !root.report.waiting
        color: Theme.outlineVariant
    }

    Heading {
        visible: !root.choosing && root.report !== null
        text: I18n.tr("Backups")
        note: root.backups.length === 0 ? I18n.tr("None yet") : I18n.tr("The last %1 made after playing are kept. The others stay until you delete them.").arg(SettingsData.savesKept)

        DButton {
            variant: "tonal"
            text: I18n.tr("Back up now")
            enabled: root.canBackUp
            onClicked: root.backUp()
        }
    }

    Item {
        id: backupsArea

        readonly property real rowHeight: Theme.listItemTwoLineHeight
        readonly property real cardWidth: Math.min(300, width * 0.4)

        width: parent.width
        height: Math.max(backupList.implicitHeight, root.chosenBackup ? card.implicitHeight : 0)
        visible: !root.choosing && root.backups.length > 0

        Column {
            id: backupList

            width: parent.width - backupsArea.cardWidth - Theme.spacingM
            spacing: Theme.groupedListGap

            Repeater {
                model: root.choosing ? [] : root.backups

                StyledButton {
                    id: row

                    required property var modelData
                    required property int index
                    readonly property bool chosen: index === root.chosenIndex

                    width: parent.width
                    height: backupsArea.rowHeight
                    radius: Theme.groupedListInnerRadius
                    color: chosen ? Theme.selectedContainer : Theme.floatingWindowNestedSurface
                    Accessible.name: root.when(modelData.created) + ", " + root.kindLabel(modelData.kind ?? "")
                    onActiveFocusChanged: {
                        if (activeFocus)
                            root.chosenIndex = index;
                    }
                    // Return and the gamepad's A put it back; a click only chooses it.
                    onClicked: root.askPutBack(modelData)
                    Keys.onDeletePressed: root.askDelete(modelData)

                    MouseArea {
                        anchors.fill: parent
                        onClicked: root.chosenIndex = row.index
                    }

                    DIcon {
                        id: rowIcon

                        anchors.left: parent.left
                        anchors.leftMargin: Theme.spacingM
                        anchors.verticalCenter: parent.verticalCenter
                        name: "history"
                        size: Theme.iconSizeMedium
                        color: row.chosen ? Theme.primary : Theme.surfaceVariantText
                    }

                    Column {
                        anchors.left: rowIcon.right
                        anchors.leftMargin: Theme.spacingM
                        anchors.right: parent.right
                        anchors.rightMargin: Theme.spacingM
                        anchors.verticalCenter: parent.verticalCenter

                        StyledText {
                            width: parent.width
                            text: root.when(row.modelData.created)
                            elide: Text.ElideRight
                            wrapMode: Text.NoWrap
                        }

                        StyledText {
                            width: parent.width
                            text: root.kindLabel(row.modelData.kind ?? "") + (row.index === 0 ? " · " + I18n.tr("Latest") : "")
                            font.pixelSize: Theme.fontSizeSmall
                            color: Theme.surfaceVariantText
                            elide: Text.ElideRight
                            wrapMode: Text.NoWrap
                        }
                    }

                    FocusRing {
                        visible: row.visualFocus
                    }
                }
            }
        }

        // The chosen backup, beside its row.
        Rectangle {
            id: card

            readonly property real rowTop: root.chosenIndex * (backupsArea.rowHeight + backupList.spacing)

            anchors.right: parent.right
            width: backupsArea.cardWidth
            implicitHeight: cardColumn.implicitHeight + Theme.spacingL * 2
            height: implicitHeight
            y: Math.max(0, Math.min(rowTop + backupsArea.rowHeight / 2 - height / 2, backupsArea.height - height))
            visible: root.chosenBackup !== null
            radius: Theme.cornerRadiusL
            color: Theme.floatingWindowNestedSurface

            Behavior on y {
                NumberAnimation {
                    duration: Theme.shortDuration
                    easing.type: Easing.OutCubic
                }
            }

            Column {
                id: cardColumn

                anchors.left: parent.left
                anchors.right: parent.right
                anchors.top: parent.top
                anchors.margins: Theme.spacingL
                spacing: Theme.spacingS

                StyledText {
                    width: parent.width
                    text: root.chosenBackup ? root.when(root.chosenBackup.created) : ""
                    font.pixelSize: Theme.fontSizeLarge
                    wrapMode: Text.Wrap
                }

                Rectangle {
                    readonly property bool lasting: !root.rotates(root.chosenBackup?.kind ?? "")

                    width: kindText.implicitWidth + Theme.spacingS * 2
                    height: kindText.implicitHeight + Theme.spacingXXS * 2
                    radius: height / 2
                    color: lasting ? Theme.secondaryContainer : Theme.surfaceContainerHighest

                    StyledText {
                        id: kindText

                        anchors.centerIn: parent
                        text: root.kindLabel(root.chosenBackup?.kind ?? "")
                        font.pixelSize: Theme.fontSizeSmall
                        font.weight: Theme.fontWeightMedium
                        color: parent.lasting ? Theme.onSecondaryContainer : Theme.surfaceVariantText
                    }
                }

                StyledText {
                    width: parent.width
                    text: root.chosenBackup ? root.filesAndSize(root.chosenBackup.files, root.chosenBackup.bytes) + "\n" + (root.rotates(root.chosenBackup.kind ?? "") ? I18n.tr("Gives way to newer ones") : I18n.tr("Kept until you delete it")) : ""
                    font.pixelSize: Theme.fontSizeSmall
                    color: Theme.surfaceVariantText
                    wrapMode: Text.Wrap
                }

                Item {
                    width: 1
                    height: Theme.spacingS
                }

                // The rows take the gamepad's presses, so these are for the mouse.
                DButton {
                    width: parent.width
                    activeFocusOnTab: false
                    text: I18n.tr("Put this back")
                    iconName: "settings_backup_restore"
                    enabled: !root.working && !Games.isRunning(root.game?.id ?? "")
                    onClicked: root.askPutBack(root.chosenBackup)
                }

                DButton {
                    width: parent.width
                    activeFocusOnTab: false
                    variant: "tonal"
                    danger: true
                    text: I18n.tr("Delete")
                    iconName: "delete"
                    enabled: !root.working
                    onClicked: root.askDelete(root.chosenBackup)
                }
            }
        }
    }

    DSearchField {
        id: searchField

        width: parent.width
        visible: root.choosing
        placeholderText: I18n.tr("The game's name")
        onTextChanged: searching.restart()
    }

    Timer {
        id: searching
        interval: 300
        onTriggered: root.search(searchField.text.trim())
    }

    Column {
        width: parent.width
        visible: root.choosing
        spacing: Theme.spacingXS

        Repeater {
            model: root.choosing ? root.names : []

            DButton {
                required property string modelData

                width: parent.width
                variant: modelData === root.report?.entry ? "tonal" : "text"
                text: modelData
                onClicked: root.choose(modelData)
            }
        }

        TextButton {
            text: I18n.tr("None of these")
            onClicked: root.choose("-")
        }

        TextButton {
            visible: root.report?.by === "choice" || root.report?.entry === ""
            text: I18n.tr("Find it by itself again")
            onClicked: root.choose("")
        }
    }

    OnDemand {
        id: confirming

        sourceComponent: ConfirmDialog {
            property var action: null

            function ask(heading, text, button, risky, then) {
                title = heading;
                message = text;
                confirmText = button;
                danger = risky;
                action = then;
                open();
            }

            onConfirmed: action?.()
        }
    }

    actions: [
        TextButton {
            visible: root.choosing
            text: I18n.tr("Back")
            onClicked: root.choosing = false
        }
    ]
}
