pragma ComponentBehavior: Bound

import QtQuick
import qs.Common
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

// Adds what winetricks offers to the prefix of a game.
OverlayDialog {
    id: root

    property string gameId: ""
    property string gameName: ""
    property var components: []
    property var chosen: []
    property bool loading: false
    property string failure: ""
    // Results stay until the user goes back to the list.
    property bool resultSeen: true
    readonly property bool progressShown: Components.current?.game === gameId && (Components.working || !resultSeen)
    readonly property string filter: searchField.text.trim().toLowerCase()
    readonly property var shown: filter === "" ? components : components.filter(entry => (entry.name + " " + entry.title).toLowerCase().includes(filter))

    function show(game) {
        gameId = game.id;
        gameName = game.name;
        components = [];
        chosen = [];
        failure = "";
        resultSeen = true;
        searchField.text = "";
        open();
        if (!progressShown)
            searchField.forceActiveFocus();
        load();
    }

    function load() {
        const id = gameId;
        loading = true;
        Backend.call("games.components", {
            "id": id
        }, result => {
            if (id !== root.gameId)
                return;
            root.loading = false;
            root.failure = result.error || "";
            root.components = result.components || [];
        });
    }

    function toggle(entry) {
        if (!entry.installed)
            chosen = chosen.includes(entry.name) ? chosen.filter(name => name !== entry.name) : [...chosen, entry.name];
    }

    function add() {
        failure = "";
        Backend.call("games.addComponents", {
            "id": gameId,
            "names": chosen
        }, result => {
            root.failure = result.error || "";
            if (!result.error)
                root.resultSeen = false;
        });
    }

    function back() {
        resultSeen = true;
        chosen = [];
        searchField.forceActiveFocus();
    }

    function titleOf(name) {
        return components.find(entry => entry.name === name)?.title ?? "";
    }

    function clock(seconds) {
        return Math.floor(seconds / 60) + ":" + String(Math.floor(seconds % 60)).padStart(2, "0");
    }

    function statusOf(name) {
        const state = Components.current;
        if (state.done.includes(name))
            return I18n.tr("Done");
        if (name !== Components.at)
            return Components.working ? I18n.tr("Waiting") : I18n.tr("Not added");
        if (!Components.working)
            return state.stopped ? I18n.tr("Stopped") : I18n.tr("Failed");
        const time = clock(Math.max(0, elapsed.now / 1000 - state.since));
        switch (state.phase) {
        case "prefix":
            return I18n.tr("Setting up the prefix, %1").arg(time);
        case "download":
            return state.percent > 0 ? I18n.tr("Downloading, %1%").arg(state.percent) : I18n.tr("Downloading");
        }
        return I18n.tr("Installing, %1").arg(time);
    }

    Timer {
        id: elapsed

        property real now: Date.now()

        interval: 1000
        repeat: true
        triggeredOnStart: true
        running: root.opened && root.progressShown && Components.working
        onTriggered: now = Date.now()
    }

    Connections {
        target: Components

        function onFinished() {
            if (Components.current.game === root.gameId)
                root.load();
        }
    }

    title: !progressShown ? I18n.tr("Add components") : I18n.tr("%1 of %2 added").arg(Components.current.done.length).arg(Components.current.names.length)
    supportingText: progressShown ? (Components.working ? I18n.tr("For the prefix of %1. This goes on when you close the dialog.") : I18n.tr("For the prefix of %1.")).arg(gameName) : I18n.tr("For the prefix of %1, with winetricks. Add only what the game needs.").arg(gameName)
    maximumWidth: 680
    cancelText: I18n.tr("Close")

    DTextField {
        id: searchField
        width: parent.width
        visible: !root.progressShown
        outlined: true
        labelText: I18n.tr("Search, such as vcrun2022")
    }

    StyledText {
        width: parent.width
        visible: root.failure !== ""
        text: root.failure
        color: Theme.error
        wrapMode: Text.Wrap
    }

    StyledText {
        width: parent.width
        visible: root.failure === "" && !root.loading && !root.progressShown && root.shown.length === 0
        text: I18n.tr("Nothing found")
        color: Theme.surfaceVariantText
    }

    DLoadingIndicator {
        anchors.horizontalCenter: parent.horizontalCenter
        visible: root.loading && !root.progressShown
    }

    DListView {
        id: list

        width: parent.width
        height: 340
        visible: root.components.length > 0 && !root.progressShown
        clip: true
        spacing: Theme.groupedListGap
        model: root.shown

        delegate: Rectangle {
            id: row

            required property var modelData
            required property int index
            readonly property bool picked: modelData.installed || root.chosen.includes(modelData.name)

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
                enabled: !row.modelData.installed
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

            Column {
                anchors.left: check.right
                anchors.right: state.left
                anchors.margins: Theme.spacingS
                anchors.verticalCenter: parent.verticalCenter

                StyledText {
                    width: parent.width
                    text: row.modelData.name
                    elide: Text.ElideRight
                    wrapMode: Text.NoWrap
                }

                StyledText {
                    width: parent.width
                    visible: text !== ""
                    text: row.modelData.title
                    font.pixelSize: Theme.fontSizeSmall
                    color: Theme.surfaceVariantText
                    elide: Text.ElideRight
                    wrapMode: Text.NoWrap
                }
            }

            StyledText {
                id: state

                anchors.right: parent.right
                anchors.rightMargin: Theme.spacingM
                anchors.verticalCenter: parent.verticalCenter
                text: row.modelData.installed ? I18n.tr("Installed") : row.modelData.kind === "fonts" ? I18n.tr("Font") : row.modelData.kind === "settings" ? I18n.tr("Setting") : ""
                font.pixelSize: Theme.fontSizeSmall
                color: Theme.surfaceVariantText
                wrapMode: Text.NoWrap
            }
        }
    }

    StyledText {
        width: parent.width
        visible: !root.progressShown && root.chosen.length > 0
        text: root.chosen.join(", ")
        color: Theme.surfaceVariantText
        elide: Text.ElideRight
        wrapMode: Text.NoWrap
    }

    DListView {
        id: progress

        width: parent.width
        height: Math.min(contentHeight, 340)
        visible: root.progressShown
        clip: true
        spacing: Theme.groupedListGap
        model: root.progressShown ? Components.current.names : []

        delegate: Rectangle {
            id: step

            required property string modelData
            readonly property bool done: Components.current?.done.includes(modelData) ?? false
            readonly property bool current: modelData === Components.at
            readonly property bool bad: current && Components.failed

            width: progress.width
            height: Theme.listItemTwoLineHeight
            radius: Theme.groupedListInnerRadius
            color: Theme.floatingWindowNestedSurface
            Accessible.role: Accessible.ListItem
            Accessible.name: modelData + ", " + status.text

            DIcon {
                id: mark

                anchors.left: parent.left
                anchors.leftMargin: Theme.spacingM
                anchors.verticalCenter: parent.verticalCenter
                name: step.done ? "check_circle" : step.bad ? "error" : step.current && Components.working ? "downloading" : "schedule"
                size: Theme.iconSizeMedium
                color: step.bad ? Theme.error : step.done || step.current && Components.working ? Theme.primary : Theme.surfaceVariantText
            }

            Column {
                anchors.left: mark.right
                anchors.leftMargin: Theme.spacingM
                anchors.right: status.left
                anchors.rightMargin: Theme.spacingS
                anchors.verticalCenter: parent.verticalCenter

                StyledText {
                    width: parent.width
                    text: step.modelData
                    elide: Text.ElideRight
                    wrapMode: Text.NoWrap
                }

                StyledText {
                    width: parent.width
                    visible: text !== ""
                    text: root.titleOf(step.modelData)
                    font.pixelSize: Theme.fontSizeSmall
                    color: Theme.surfaceVariantText
                    elide: Text.ElideRight
                    wrapMode: Text.NoWrap
                }
            }

            StyledText {
                id: status

                anchors.right: parent.right
                anchors.rightMargin: Theme.spacingM
                anchors.verticalCenter: parent.verticalCenter
                text: Components.current ? root.statusOf(step.modelData) : ""
                font.pixelSize: Theme.fontSizeSmall
                color: step.bad ? Theme.error : Theme.surfaceVariantText
                wrapMode: Text.NoWrap
            }
        }
    }

    StyledText {
        width: parent.width
        visible: root.progressShown && text !== ""
        text: Components.current?.output.join("\n") ?? ""
        font.pixelSize: Theme.fontSizeSmall
        color: Theme.surfaceVariantText
        wrapMode: Text.WrapAnywhere
    }

    actions: [
        DButton {
            readonly property bool stopping: Components.working && Games.isStopping(Components.toolId)

            text: !root.progressShown ? I18n.tr("Add") : !Components.working ? I18n.tr("Back to the list") : stopping ? I18n.tr("Stopping…") : Games.canForce(Components.toolId) ? I18n.tr("Force stop") : I18n.tr("Stop")
            enabled: root.progressShown ? !stopping : root.chosen.length > 0
            onClicked: {
                if (!root.progressShown)
                    root.add();
                else if (Components.working)
                    Games.stop({
                        "id": Components.toolId
                    }, Games.canForce(Components.toolId));
                else
                    root.back();
            }
        }
    ]
}
