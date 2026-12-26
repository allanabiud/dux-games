pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import qs.Common
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

// The log of a game's last run, followed as it grows while the game runs.
OverlayDialog {
    id: root

    property var game: null
    property string file: ""
    property int offset: -1
    property string text: ""
    property bool cut: false
    property string failure: ""
    property bool reading: false
    readonly property bool running: Games.isRunning(game?.id ?? "")
    // What is shown, so a long run does not fill the memory.
    readonly property int kept: 512 * 1024
    readonly property var padHints: [["next", I18n.tr("Page")], ["menu", I18n.tr("Copy")], ["back", I18n.tr("Close")]]

    function show(target) {
        game = target;
        file = "";
        offset = -1;
        text = "";
        cut = false;
        failure = "";
        open();
        read();
    }

    function read() {
        if (reading || !game)
            return;
        reading = true;
        Backend.call("games.log", {
            "id": game.id,
            "file": file,
            "offset": offset
        }, result => {
            root.reading = false;
            if (result.error) {
                root.failure = result.error;
                return;
            }
            const following = view.atEnd;
            root.failure = "";
            root.file = result.file;
            root.offset = result.offset;
            if (result.restart) {
                root.text = result.text;
                root.cut = result.cut;
            } else if (result.text !== "") {
                const joined = root.text + result.text;
                root.cut = root.cut || joined.length > root.kept;
                root.text = joined.length > root.kept ? joined.slice(joined.length - root.kept) : joined;
            }
            if (following || result.restart)
                Qt.callLater(view.toEnd);
        });
    }

    function scrollBy(lines) {
        view.contentY = Math.max(0, Math.min(view.contentHeight - view.height, view.contentY + lines * Theme.fontSizeMedium * 1.4));
    }

    // Up and down scroll the log, which has nothing to focus inside.
    function padMove(action) {
        switch (action) {
        case "up":
        case "down":
            scrollBy(action === "down" ? 6 : -6);
            return true;
        }
        return false;
    }

    // The shoulder buttons scroll a page.
    // The selected lines, or else all that is shown.
    function copy() {
        Quickshell.clipboardText = log.selectedText !== "" ? log.selectedText : root.text;
        ToastService.info(log.selectedText !== "" ? I18n.tr("Copied the selection") : I18n.tr("Copied the log"));
    }

    function padAction(action) {
        switch (action) {
        case "menu":
            copy();
            return true;
        case "previous":
        case "next":
            scrollBy((action === "next" ? 1 : -1) * Math.max(1, Math.floor(view.height / (Theme.fontSizeMedium * 1.4)) - 2));
            return true;
        }
        return false;
    }

    title: game ? I18n.tr("Logs of %1").arg(game.name) : I18n.tr("Logs")
    maximumWidth: 1000
    showCancel: false

    // Only while it is open and the game runs.
    Timer {
        interval: 1000
        repeat: true
        running: root.visible && root.running
        onTriggered: root.read()
    }

    // The last lines come in once the game is gone.
    onRunningChanged: {
        if (!running && visible)
            read();
    }

    StyledText {
        width: parent.width
        text: (root.running ? I18n.tr("Live while %1 runs").arg(root.game?.name ?? "") : I18n.tr("Last run")) + (root.file ? " · " + Paths.shortenHome(root.file) : "")
        color: Theme.surfaceVariantText
        elide: Text.ElideMiddle
        wrapMode: Text.NoWrap
    }

    StyledText {
        width: parent.width
        visible: root.failure !== ""
        text: root.failure
        color: Theme.error
        wrapMode: Text.Wrap
    }

    Rectangle {
        width: parent.width
        height: Math.max(240, root.paneHeight)
        visible: root.failure === ""
        radius: Theme.cornerRadiusL
        color: Theme.floatingWindowNestedSurface

        DFlickable {
            id: view

            readonly property bool atEnd: contentY >= contentHeight - height - Theme.spacingL

            function toEnd() {
                contentY = Math.max(0, contentHeight - height);
            }

            anchors.fill: parent
            anchors.margins: Theme.spacingM
            clip: true
            contentWidth: width
            contentHeight: log.implicitHeight

            TextEdit {
                id: log

                width: view.width
                readOnly: true
                selectByMouse: true
                activeFocusOnTab: false
                wrapMode: TextEdit.WrapAnywhere
                textFormat: TextEdit.PlainText
                text: (root.cut ? I18n.tr("[Only the end of the log is shown]") + "\n" : "") + root.text
                font.family: Theme.monoFontFamily
                font.pixelSize: Theme.fontSizeSmall
                color: Theme.surfaceText
                selectionColor: Theme.primaryContainer
                selectedTextColor: Theme.onPrimaryContainer
            }
        }
    }

    actions: [
        TextButton {
            text: I18n.tr("Copy")
            enabled: root.text !== ""
            onClicked: root.copy()
        },
        TextButton {
            text: I18n.tr("Open folder")
            enabled: root.file !== ""
            onClicked: Qt.openUrlExternally(Paths.fileUrl(root.game.logs))
        },
        TextButton {
            text: I18n.tr("Close")
            onClicked: root.close()
        }
    ]
}
