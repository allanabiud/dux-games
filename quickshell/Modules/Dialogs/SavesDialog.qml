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
    property bool working: false
    property string failure: ""
    property string notice: ""
    // Picking the game's entry in the list of save locations, when the one found is wrong.
    property alias confirming: confirming
    property bool choosing: false
    property var names: []
    readonly property var backups: report?.backups ?? []
    readonly property alias confirmItem: confirming.item

    function show(target) {
        game = target;
        report = null;
        failure = "";
        notice = "";
        choosing = false;
        open();
        load();
    }

    function load() {
        const id = game.id;
        loading = true;
        Backend.call("saves.find", {
            "id": id
        }, result => {
            if (id !== root.game?.id)
                return;
            root.loading = false;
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
        const date = new Date(created);
        return Qt.formatDateTime(date, Qt.locale().dateTimeFormat(Locale.ShortFormat));
    }

    function size(bytes) {
        return bytes >= 1e6 ? Downloads.size(bytes) : I18n.tr("%1 KB").arg(Math.max(1, Math.round(bytes / 1e3)));
    }

    function describe() {
        if (loading)
            return I18n.tr("Looking for saves…");
        if (!report)
            return "";
        if (report.entry === "")
            return I18n.tr("Where this game saves is not known.");
        if (report.waiting)
            return I18n.tr("Its prefix is made when it first starts, and its saves are found then.");
        if (report.files.length === 0)
            return I18n.tr("Known as %1, with no saves on this computer yet.").arg(report.entry);
        return I18n.tr("Known as %1: %2 files, %3.").arg(report.entry).arg(report.files.length).arg(size(report.bytes));
    }

    title: I18n.tr("Saves")
    supportingText: game?.name ?? ""
    maximumWidth: 560
    cancelText: I18n.tr("Close")

    StyledText {
        width: parent.width
        visible: text !== "" && !root.choosing
        text: root.describe()
        wrapMode: Text.Wrap
    }

    StyledText {
        width: parent.width
        visible: root.report?.registry === true && !root.choosing
        text: I18n.tr("Some of its data is in the registry, which is not backed up.")
        font.pixelSize: Theme.fontSizeSmall
        color: Theme.surfaceVariantText
        wrapMode: Text.Wrap
    }

    StyledText {
        width: parent.width
        visible: text !== ""
        text: root.failure || root.notice
        color: root.failure ? Theme.error : Theme.primary
        wrapMode: Text.Wrap
    }

    StyledText {
        width: parent.width
        visible: !root.choosing && root.report !== null && root.backups.length === 0
        text: I18n.tr("No backups yet")
        color: Theme.surfaceVariantText
    }

    Column {
        width: parent.width
        visible: !root.choosing
        spacing: Theme.groupedListGap

        Repeater {
            model: root.choosing ? [] : root.backups

            Rectangle {
                id: row

                required property var modelData
                required property int index

                width: parent.width
                height: Theme.listItemTwoLineHeight
                radius: Theme.groupedListInnerRadius
                color: Theme.floatingWindowNestedSurface
                Accessible.role: Accessible.ListItem
                Accessible.name: root.when(modelData.created)

                Column {
                    anchors.left: parent.left
                    anchors.leftMargin: Theme.spacingM
                    anchors.right: putBack.left
                    anchors.rightMargin: Theme.spacingS
                    anchors.verticalCenter: parent.verticalCenter

                    StyledText {
                        width: parent.width
                        text: root.when(row.modelData.created) + (row.index === 0 ? " · " + I18n.tr("Latest") : "")
                        elide: Text.ElideRight
                        wrapMode: Text.NoWrap
                    }

                    StyledText {
                        width: parent.width
                        text: I18n.tr("%1 files, %2").arg(row.modelData.files).arg(root.size(row.modelData.bytes))
                        font.pixelSize: Theme.fontSizeSmall
                        color: Theme.surfaceVariantText
                        elide: Text.ElideRight
                        wrapMode: Text.NoWrap
                    }
                }

                DButton {
                    id: putBack

                    anchors.right: parent.right
                    anchors.rightMargin: Theme.spacingS
                    anchors.verticalCenter: parent.verticalCenter
                    variant: "tonal"
                    text: I18n.tr("Put back")
                    enabled: !root.working && !Games.isRunning(root.game?.id ?? "")
                    onClicked: confirming.get().ask(row.modelData)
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
            property var backup: null

            function ask(chosen) {
                backup = chosen;
                open();
            }

            title: I18n.tr("Put these saves back?")
            message: I18n.tr("The saves of %1 replace the ones there now, which are backed up first.").arg(backup ? root.when(backup.created) : "")
            confirmText: I18n.tr("Put back")
            danger: false
            onConfirmed: root.putBack(backup)
        }
    }

    actions: [
        TextButton {
            visible: !root.loading && root.report !== null
            text: root.choosing ? I18n.tr("Back") : I18n.tr("Not this game?")
            onClicked: {
                if (root.choosing)
                    root.choosing = false;
                else
                    root.startChoosing();
            }
        },
        DButton {
            visible: !root.choosing
            text: I18n.tr("Back up now")
            enabled: !root.loading && !root.working && (root.report?.files.length ?? 0) > 0
            onClicked: root.backUp()
        }
    ]
}
