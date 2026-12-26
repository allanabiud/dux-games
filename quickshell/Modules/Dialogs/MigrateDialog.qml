pragma ComponentBehavior: Bound

import QtQuick
import qs.Common
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

// Points games to where their folders were moved, or moves Windows games to another runner. Only the library changes.
OverlayDialog {
    id: root

    // jobs, folders, review or runner
    property string page: "jobs"
    // install or prefix, for the folders
    property string kind: ""
    property var missing: ({
            "install": 0,
            "prefix": 0
        })
    property var folders: []
    property var moves: []
    property string filter: "all"
    property string query: ""
    // What was ticked or unticked by hand; the rest follow whether the game is found.
    property var picks: ({})
    property bool working: false
    property string failure: ""
    property string runnerFrom: ""
    property string runnerTo: ""
    property bool dropOld: false

    readonly property var windowsGames: Games.games.filter(game => Games.isWindows(game) && !game.launcher)
    readonly property var runnersInUse: [...new Set(windowsGames.map(game => game.runner || "default"))]
    readonly property var runnerGames: windowsGames.filter(game => (game.runner || "default") === runnerFrom).map(game => ({
                "id": game.id,
                "name": game.name,
                "lastPlayed": game.lastPlayed ?? 0,
                "found": true
            })).sort((a, b) => a.name.localeCompare(b.name))
    readonly property var entries: page === "runner" ? runnerGames : moves
    readonly property var filters: page === "runner" ? [["all", I18n.tr("All")], ["played", I18n.tr("Played")], ["never", I18n.tr("Never played")]] : [["all", I18n.tr("All")], ["found", I18n.tr("Will update")], ["missing", I18n.tr("Not found")]]
    readonly property var shown: entries.filter(entry => passes(entry, filter) && (query === "" || entry.name.toLowerCase().includes(query.toLowerCase())))
    readonly property var ticked: entries.filter(entry => isTicked(entry))
    readonly property bool allShownTicked: shown.length > 0 && shown.every(entry => isTicked(entry))
    readonly property bool listing: page === "review" || page === "runner"
    readonly property var padHints: listing ? [["accept", I18n.tr("Tick")], ["play", allShownTicked ? I18n.tr("Untick all") : I18n.tr("Tick all")], ["next", I18n.tr("Filter")], ["menu", I18n.tr("Search")], ["settings", page === "runner" ? I18n.tr("Migrate") : I18n.tr("Update")], ["back", I18n.tr("Back")]] : [["accept", I18n.tr("Select")], ["back", page === "jobs" ? I18n.tr("Close") : I18n.tr("Back")]]

    function start() {
        page = "jobs";
        failure = "";
        open();
        for (const each of ["install", "prefix"])
            Backend.call("migrate.folders", {
                "kind": each
            }, result => {
                if (!result.error)
                    root.missing = Object.assign({}, root.missing, {
                        [each]: result.missing
                    });
            });
    }

    function chooseFolders(which) {
        kind = which;
        page = "folders";
        failure = "";
        folders = [];
        fromField.text = "";
        toField.text = "";
        Backend.call("migrate.folders", {
            "kind": which
        }, result => {
            root.folders = result.folders ?? [];
            if (root.folders.length > 0 && root.folders[0].missing > 0)
                fromField.text = root.folders[0].path;
        });
    }

    function review() {
        const from = fromField.text.trim();
        const to = toField.text.trim();
        if (from === "" || to === "")
            return;
        working = true;
        failure = "";
        Backend.call("migrate.preview", {
            "kind": kind,
            "from": from,
            "to": to
        }, result => {
            root.working = false;
            if (result.error) {
                root.failure = result.error;
                return;
            }
            if (result.games.length === 0) {
                root.failure = I18n.tr("No games are in that folder");
                return;
            }
            root.moves = result.games;
            root.showList("review");
        });
    }

    function chooseRunner() {
        runnerFrom = runnersInUse.includes(runnerFrom) ? runnerFrom : runnersInUse[0] ?? "";
        runnerTo = runnerChoices().find(id => id !== runnerFrom) ?? "";
        dropOld = false;
        showList("runner");
    }

    function showList(which) {
        picks = {};
        filter = "all";
        query = "";
        searchField.text = "";
        failure = "";
        page = which;
    }

    function runnerChoices() {
        return ["default", ...Runners.choices];
    }

    function runnerLabel(id) {
        return id === "default" ? I18n.tr("Default runner") : Runners.label(id);
    }

    function passes(entry, key) {
        switch (key) {
        case "found":
            return entry.found;
        case "missing":
            return !entry.found;
        case "played":
            return entry.lastPlayed > 0;
        case "never":
            return !entry.lastPlayed;
        }
        return true;
    }

    function isTicked(entry) {
        return picks[entry.id] ?? entry.found;
    }

    function toggle(entry) {
        picks = Object.assign({}, picks, {
            [entry.id]: !isTicked(entry)
        });
    }

    function toggleAll() {
        const next = Object.assign({}, picks);
        const tick = !allShownTicked;
        for (const entry of shown)
            next[entry.id] = tick;
        picks = next;
    }

    function turnFilter(delta) {
        const keys = filters.map(each => each[0]);
        filter = keys[(keys.indexOf(filter) + delta + keys.length) % keys.length];
    }

    function apply() {
        const ids = ticked.map(entry => entry.id);
        if (ids.length === 0 || working)
            return;
        working = true;
        failure = "";
        const runner = page === "runner";
        const old = runnerFrom;
        Backend.call(runner ? "migrate.runner" : "migrate.apply", runner ? {
            "to": runnerTo === "default" ? "" : runnerTo,
            "ids": ids
        } : {
            "from": fromField.text.trim(),
            "to": toField.text.trim(),
            "ids": ids
        }, result => {
            root.working = false;
            if (result.error) {
                root.failure = result.error;
                return;
            }
            ToastService.info(result.moved === 1 ? I18n.tr("Migrated 1 game") : I18n.tr("Migrated %1 games").arg(result.moved));
            if (runner && root.dropOld && Runners.runners.some(each => each.id === old) && !Games.games.some(game => game.runner === old && !ids.includes(game.id)))
                Games.call("runners.remove", {
                    "id": old
                });
            root.close();
        });
    }

    function back() {
        failure = "";
        page = page === "review" ? "folders" : "jobs";
    }

    // LB and RB change the filter, X ticks or unticks all shown, Y goes to the search.
    function padAction(action) {
        if (!listing)
            return false;
        switch (action) {
        case "next":
        case "previous":
            turnFilter(action === "next" ? 1 : -1);
            return true;
        case "play":
            toggleAll();
            return true;
        case "menu":
            searchField.forceActiveFocus();
            return true;
        }
        return false;
    }

    title: page === "runner" ? I18n.tr("Migrate runner") : page === "jobs" ? I18n.tr("Migrate games") : kind === "prefix" ? I18n.tr("Migrate prefixes") : I18n.tr("Migrate installation folder")
    maximumWidth: 860
    showCancel: false

    component RunnerChoice: Item {
        id: choice

        property alias label: name.text
        // The same for both, so their dropdowns line up.
        property real labelWidth: 0
        property alias options: dropdown.options
        property alias optionValues: dropdown.optionValues
        property alias currentValue: dropdown.currentValue

        signal valueChanged(var value)

        width: parent.width
        height: dropdown.height

        StyledText {
            id: name

            width: choice.labelWidth
            anchors.verticalCenter: parent.verticalCenter
            font.weight: Theme.fontWeightMedium
            color: Theme.primary
        }

        DDropdown {
            id: dropdown

            anchors.left: name.right
            anchors.right: parent.right
            dropdownWidth: width
            onValueChanged: value => choice.valueChanged(value)
        }
    }

    TextMetrics {
        id: fromWidth
        font.pixelSize: Theme.fontSizeMedium
        font.weight: Theme.fontWeightMedium
        text: I18n.tr("From")
    }

    TextMetrics {
        id: toWidth
        font.pixelSize: Theme.fontSizeMedium
        font.weight: Theme.fontWeightMedium
        text: I18n.tr("To")
    }

    component Job: StyledButton {
        id: job

        property string iconName: ""
        property string label: ""
        property string detail: ""
        property string count: ""

        width: parent?.width ?? 0
        height: Theme.listItemTwoLineHeight + Theme.spacingS
        radius: Theme.cornerRadiusL
        color: Theme.floatingWindowNestedSurface
        Accessible.name: label

        DIcon {
            id: jobIcon

            anchors.left: parent.left
            anchors.leftMargin: Theme.spacingL
            anchors.verticalCenter: parent.verticalCenter
            name: job.iconName
            size: Theme.iconSizeMedium
            color: Theme.primary
        }

        Column {
            anchors.left: jobIcon.right
            anchors.leftMargin: Theme.spacingL
            anchors.right: jobCount.left
            anchors.rightMargin: Theme.spacingM
            anchors.verticalCenter: parent.verticalCenter

            StyledText {
                width: parent.width
                text: job.label
                font.weight: Theme.fontWeightMedium
            }

            StyledText {
                width: parent.width
                text: job.detail
                font.pixelSize: Theme.fontSizeSmall
                color: Theme.surfaceVariantText
                wrapMode: Text.Wrap
            }
        }

        StyledText {
            id: jobCount

            anchors.right: parent.right
            anchors.rightMargin: Theme.spacingL
            anchors.verticalCenter: parent.verticalCenter
            text: job.count
            font.pixelSize: Theme.fontSizeSmall
            color: Theme.surfaceVariantText
        }

        FocusRing {
            visible: job.visualFocus
        }
    }

    // Where the gamepad and keyboard start on each page.
    function focusStart() {
        switch (page) {
        case "jobs":
            installJob.forceActiveFocus();
            return;
        case "folders":
            (folderList.count > 0 ? folderList.itemAt(0) : fromField).forceActiveFocus();
            return;
        }
        filterBar.forceActiveFocus();
    }

    onOpened: Qt.callLater(focusStart)
    onPageChanged: Qt.callLater(focusStart)

    Column {
        width: parent.width
        visible: root.page === "jobs"
        spacing: Theme.spacingS

        StyledText {
            width: parent.width
            text: I18n.tr("What do you want to migrate?")
            color: Theme.surfaceVariantText
        }

        Job {
            id: installJob

            iconName: "folder"
            label: I18n.tr("Installation folder")
            detail: I18n.tr("Moved your games? Point them to their new folder.")
            count: root.missing.install > 0 ? I18n.tr("%1 not found").arg(root.missing.install) : ""
            onClicked: root.chooseFolders("install")
        }

        Job {
            iconName: "folder_special"
            label: I18n.tr("Prefixes")
            detail: I18n.tr("Moved the prefixes of Windows games? Point them to the new folder.")
            count: root.missing.prefix > 0 ? I18n.tr("%1 not found").arg(root.missing.prefix) : ""
            onClicked: root.chooseFolders("prefix")
        }

        Job {
            visible: root.windowsGames.length > 0
            iconName: "deployed_code"
            label: I18n.tr("Runner")
            detail: I18n.tr("Move Windows games to another Proton or Wine build.")
            count: root.windowsGames.length === 1 ? I18n.tr("1 game") : I18n.tr("%1 games").arg(root.windowsGames.length)
            onClicked: root.chooseRunner()
        }

        StyledText {
            width: parent.width
            text: I18n.tr("Only your library changes. Move the folders yourself first; no game files are moved or changed.")
            font.pixelSize: Theme.fontSizeSmall
            color: Theme.surfaceVariantText
            wrapMode: Text.Wrap
        }
    }

    Column {
        width: parent.width
        visible: root.page === "folders"
        spacing: Theme.spacingS
        // Escape and the gamepad's B go back a page.
        Keys.onEscapePressed: root.back()

        StyledText {
            width: parent.width
            text: root.kind === "prefix" ? I18n.tr("Move it first with your file manager. This only changes where your Windows games look for their prefixes.") : I18n.tr("Move it first with your file manager. This only changes where your games are looked for.")
            color: Theme.surfaceVariantText
            wrapMode: Text.Wrap
        }

        StyledText {
            text: I18n.tr("Where it was")
            font.weight: Theme.fontWeightMedium
            color: Theme.primary
        }

        Repeater {
            id: folderList

            model: root.page === "folders" ? root.folders : []

            StyledButton {
                id: folderRow

                required property var modelData
                readonly property bool chosen: fromField.text.trim() === modelData.path

                width: parent.width
                height: Theme.listItemHeight
                radius: Theme.groupedListInnerRadius
                color: chosen ? Theme.selectedContainer : Theme.floatingWindowNestedSurface
                Accessible.name: modelData.path
                onClicked: fromField.text = modelData.path

                StyledText {
                    anchors.left: parent.left
                    anchors.leftMargin: Theme.spacingL
                    anchors.right: folderCount.left
                    anchors.rightMargin: Theme.spacingM
                    anchors.verticalCenter: parent.verticalCenter
                    text: Paths.shortenHome(folderRow.modelData.path)
                    elide: Text.ElideMiddle
                    wrapMode: Text.NoWrap
                }

                StyledText {
                    id: folderCount

                    anchors.right: parent.right
                    anchors.rightMargin: Theme.spacingL
                    anchors.verticalCenter: parent.verticalCenter
                    text: (folderRow.modelData.games === 1 ? I18n.tr("1 game") : I18n.tr("%1 games").arg(folderRow.modelData.games)) + (folderRow.modelData.missing > 0 ? " · " + I18n.tr("%1 not found").arg(folderRow.modelData.missing) : "")
                    font.pixelSize: Theme.fontSizeSmall
                    color: folderRow.modelData.missing > 0 ? Theme.primary : Theme.surfaceVariantText
                }

                FocusRing {
                    visible: folderRow.visualFocus
                }
            }
        }

        PathField {
            id: fromField

            width: parent.width
            folder: true
            label: I18n.tr("Where it was")
            dialogTitle: I18n.tr("Choose where it was")
        }

        StyledText {
            text: I18n.tr("Where it is now")
            font.weight: Theme.fontWeightMedium
            color: Theme.primary
        }

        PathField {
            id: toField

            width: parent.width
            folder: true
            label: I18n.tr("Where it is now")
            dialogTitle: I18n.tr("Choose where it is now")
            startDir: fromField.text.trim().replace(/\/[^/]*\/?$/, "")
            onAccepted: root.review()
        }
    }

    Column {
        width: parent.width
        visible: root.listing
        spacing: Theme.spacingS
        // Escape and the gamepad's B go back a page.
        Keys.onEscapePressed: root.back()

        StyledText {
            width: parent.width
            visible: root.page === "review"
            text: Paths.shortenHome(fromField.text.trim()) + " → " + Paths.shortenHome(toField.text.trim())
            color: Theme.surfaceVariantText
            elide: Text.ElideMiddle
            wrapMode: Text.NoWrap
        }

        // One above the other, so the gamepad moves between them with up and down while left and right change them.
        Column {
            width: parent.width
            visible: root.page === "runner"
            spacing: Theme.spacingS

            RunnerChoice {
                label: I18n.tr("From")
                labelWidth: Math.max(fromWidth.advanceWidth, toWidth.advanceWidth) + Theme.spacingM
                options: root.runnersInUse.map(id => root.runnerLabel(id) + " · " + root.windowsGames.filter(game => (game.runner || "default") === id).length)
                optionValues: root.runnersInUse
                currentValue: root.runnerFrom
                onValueChanged: value => {
                    root.runnerFrom = value;
                    root.picks = {};
                }
            }

            RunnerChoice {
                label: I18n.tr("To")
                labelWidth: Math.max(fromWidth.advanceWidth, toWidth.advanceWidth) + Theme.spacingM
                options: root.runnerChoices().map(id => root.runnerLabel(id))
                optionValues: root.runnerChoices()
                currentValue: root.runnerTo
                onValueChanged: value => root.runnerTo = value
            }
        }

        DTabBar {
            id: filterBar

            width: parent.width
            showIcons: false
            equalWidthTabs: false
            activeFocusOnTab: true
            model: root.filters.map(each => ({
                        "text": each[1] + " " + root.entries.filter(entry => root.passes(entry, each[0])).length
                    }))
            currentIndex: root.filters.findIndex(each => each[0] === root.filter)
            onTabClicked: index => root.filter = root.filters[index][0]
        }

        Row {
            width: parent.width
            spacing: Theme.spacingM

            DSearchField {
                id: searchField

                width: parent.width - tickCount.width - tickAll.width - parent.spacing * 2
                placeholderText: I18n.tr("Search %1 games").arg(root.entries.length)
                onTextChanged: root.query = text.trim()
            }

            StyledText {
                id: tickCount

                anchors.verticalCenter: parent.verticalCenter
                text: I18n.tr("%1 ticked").arg(root.ticked.length)
                font.pixelSize: Theme.fontSizeSmall
                color: Theme.surfaceVariantText
            }

            DButton {
                id: tickAll

                anchors.verticalCenter: parent.verticalCenter
                variant: "tonal"
                enabled: root.shown.length > 0
                text: root.allShownTicked ? I18n.tr("Untick all %1").arg(root.shown.length) : I18n.tr("Tick all %1").arg(root.shown.length)
                onClicked: root.toggleAll()
            }
        }

        DListView {
            id: entryList

            width: parent.width
            height: Math.max(Theme.listItemHeight * 3, root.paneHeight - Theme.listItemHeight * 2)
            clip: true
            spacing: Theme.spacingXXS
            model: root.listing ? root.shown : []

            delegate: StyledButton {
                id: entryRow

                required property var modelData
                required property int index
                readonly property bool on: root.isTicked(modelData)

                width: entryList.width
                height: Theme.buttonHeightS + Theme.spacingXS
                radius: Theme.cornerRadiusM
                color: entryRow.on ? Theme.withAlpha(Theme.surfaceText, 0.04) : "transparent"
                Accessible.name: modelData.name
                Accessible.checkable: true
                Accessible.checked: on
                onClicked: root.toggle(modelData)
                onActiveFocusChanged: {
                    if (activeFocus)
                        entryList.positionViewAtIndex(index, ListView.Contain);
                }

                DIcon {
                    id: tick

                    anchors.left: parent.left
                    anchors.leftMargin: Theme.spacingM
                    anchors.verticalCenter: parent.verticalCenter
                    name: entryRow.on ? "check_box" : "check_box_outline_blank"
                    filled: entryRow.on
                    size: Theme.iconSize
                    color: entryRow.on ? Theme.primary : Theme.surfaceVariantText
                }

                StyledText {
                    id: entryName

                    anchors.left: tick.right
                    anchors.leftMargin: Theme.spacingM
                    anchors.verticalCenter: parent.verticalCenter
                    width: Math.min(implicitWidth, entryRow.width * 0.32)
                    text: entryRow.modelData.name
                    elide: Text.ElideRight
                    wrapMode: Text.NoWrap
                }

                StyledText {
                    anchors.left: entryName.right
                    anchors.leftMargin: Theme.spacingL
                    anchors.right: parent.right
                    anchors.rightMargin: Theme.spacingM
                    anchors.verticalCenter: parent.verticalCenter
                    text: root.page === "runner" ? Games.lastPlayed(entryRow.modelData) : entryRow.modelData.found ? Paths.shortenHome(entryRow.modelData.from) + " → " + Paths.shortenHome(entryRow.modelData.to) : I18n.tr("Not in the new folder")
                    font.pixelSize: Theme.fontSizeSmall
                    color: root.page !== "runner" && !entryRow.modelData.found ? Theme.error : Theme.surfaceVariantText
                    horizontalAlignment: Text.AlignRight
                    elide: Text.ElideMiddle
                    wrapMode: Text.NoWrap
                }

                FocusRing {
                    visible: entryRow.visualFocus
                }
            }
        }

        StyledText {
            width: parent.width
            visible: root.listing && root.shown.length === 0
            text: I18n.tr("No games here")
            color: Theme.surfaceVariantText
        }

        DToggle {
            width: parent.width
            visible: root.page === "runner" && Runners.runners.some(each => each.id === root.runnerFrom)
            text: I18n.tr("Delete %1 when no game uses it").arg(root.runnerLabel(root.runnerFrom))
            checked: root.dropOld
            onToggled: checked => root.dropOld = checked
        }

        StyledText {
            width: parent.width
            text: root.page === "runner" ? I18n.tr("Their prefixes stay as they are. Your library is backed up first.") : I18n.tr("Your library is backed up first.")
            font.pixelSize: Theme.fontSizeSmall
            color: Theme.surfaceVariantText
            wrapMode: Text.Wrap
        }
    }

    StyledText {
        width: parent.width
        visible: root.failure !== ""
        text: root.failure
        color: Theme.error
        wrapMode: Text.Wrap
    }

    actions: [
        TextButton {
            text: root.page === "jobs" ? I18n.tr("Cancel") : I18n.tr("Back")
            onClicked: root.page === "jobs" ? root.close() : root.back()
        },
        DButton {
            visible: root.page === "folders"
            text: I18n.tr("Next")
            enabled: !root.working && fromField.text.trim() !== "" && toField.text.trim() !== ""
            onClicked: root.review()
        },
        DButton {
            visible: root.listing
            text: root.page === "runner" ? (root.ticked.length === 1 ? I18n.tr("Migrate 1 game") : I18n.tr("Migrate %1 games").arg(root.ticked.length)) : root.ticked.length === 1 ? I18n.tr("Update 1 game") : I18n.tr("Update %1 games").arg(root.ticked.length)
            enabled: !root.working && root.ticked.length > 0 && (root.page !== "runner" || root.runnerTo !== root.runnerFrom)
            onClicked: root.apply()
        }
    ]
}
