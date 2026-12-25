import QtQuick
import qs.Common
import qs.DCommon.Settings as DSettings
import qs.DCommon.Widgets

// The pages behind a shared heading, and the search across all of them.
Item {
    id: root

    property int currentIndex: 0
    property real windowButtonsReserve: 0
    property FloatingWindowControls windowDragControls: null
    property string searchQuery: ""
    property var results: []
    property var matchCounts: []

    readonly property bool searching: searchQuery.trim() !== ""
    readonly property real pageHeaderHeight: pageHeader.height
    readonly property Item scroller: {
        if (searching)
            return resultsPage;
        return pages.count > currentIndex ? pages.itemAt(currentIndex).item : null;
    }
    readonly property var pageComponents: [gamesPage, artworkPage, backupsPage, runnersPage, controlsPage, systemPage, appearancePage, aboutPage]
    readonly property var pageLabels: [I18n.tr("Library"), I18n.tr("Artwork"), I18n.tr("Backups"), I18n.tr("Runners"), I18n.tr("Controls"), I18n.tr("System"), I18n.tr("Appearance"), I18n.tr("About")]

    signal resultPicked(int page, var row)
    signal backRequested

    function collectRows(item, out, state) {
        for (const child of item.children) {
            if (!child.visible)
                continue;
            if (child.isSettingsCard === true)
                state.section = child.title;
            if (child.isSettingsRow === true) {
                if (child.title !== "")
                    out.push({
                        "row": child,
                        "section": state.section
                    });
                continue;
            }
            collectRows(child, out, state);
        }
        return out;
    }

    function rebuildResults() {
        if (!searching) {
            results = [];
            matchCounts = [];
            return;
        }
        const found = [];
        const counts = [];
        for (let page = 0; page < pages.count; page++) {
            counts.push(0);
            const item = pages.itemAt(page)?.item;
            if (!item)
                continue;
            for (const hit of collectRows(item, [], {
                "section": ""
            })) {
                const score = SettingsSearch.score(searchQuery, hit.row.title, hit.row.subtitle, hit.row.keywords);
                if (score <= 0)
                    continue;
                counts[page]++;
                found.push({
                    "page": page,
                    "order": found.length,
                    "score": score,
                    "title": hit.row.title,
                    "where": [pageLabels[page], hit.section].filter(part => part !== "").join(" · "),
                    "row": hit.row
                });
            }
        }
        found.sort((a, b) => b.score - a.score || a.order - b.order);
        results = found;
        matchCounts = counts;
    }

    function pickFirst() {
        if (results.length === 0)
            return;
        resultPicked(results[0].page, results[0].row);
    }

    function revealRow(row) {
        revealTimer.row = row;
        revealTimer.restart();
    }

    function scrollToRow(row) {
        if (!row)
            return;
        let page = row.parent;
        while (page && page.isSettingsPage !== true)
            page = page.parent;
        if (!page)
            return;
        page.revealRow(row);
        flashTimer.flash(row);
    }

    onSearchQueryChanged: rebuild.restart()

    Timer {
        id: rebuild

        interval: 0
        onTriggered: root.rebuildResults()
    }

    Timer {
        id: flashTimer

        property Item row: null

        function flash(next) {
            clear();
            row = next;
            row.highlighted = true;
            restart();
        }

        function clear() {
            if (row)
                row.highlighted = false;
            row = null;
        }

        interval: SettingsMetrics.flashHold
        onTriggered: clear()
    }

    Timer {
        id: revealTimer

        property var row: null

        interval: 0
        onTriggered: {
            if (row)
                root.scrollToRow(row);
            row = null;
        }
    }

    DWindowDragArea {
        x: -SettingsMetrics.panePadding
        width: parent.width + SettingsMetrics.panePadding * 2
        height: pageHeader.height
        controls: root.windowDragControls
    }

    // The page scrolls away behind its header
    Loader {
        anchors.left: pagesHost.left
        anchors.right: pagesHost.right
        height: pageHeader.height
        active: root.scroller?.isSettingsPage ?? false
        sourceComponent: DEdgeFade {
            target: root.scroller

            Binding {
                target: root.scroller
                property: "fadeEdges"
                value: false
            }
        }
    }

    Item {
        id: pageHeader

        width: Math.min(SettingsMetrics.contentMaxWidth, parent.width)
        anchors.horizontalCenter: parent.horizontalCenter
        height: Math.max(SettingsMetrics.pageHeaderHeight, pageHeading.implicitHeight + Theme.spacingM * 2)

        DActionButton {
            id: backButton

            anchors.left: parent.left
            anchors.verticalCenter: parent.verticalCenter
            buttonSize: Theme.buttonHeightS
            iconName: "arrow_back"
            tooltipText: I18n.tr("Close Settings")
            onClicked: root.backRequested()
        }

        StyledText {
            id: pageHeading
            anchors.left: backButton.right
            anchors.leftMargin: Theme.spacingS
            anchors.right: parent.right
            anchors.rightMargin: Math.max(0, root.windowButtonsReserve - SettingsMetrics.panePadding - (root.width - pageHeader.width) / 2)
            anchors.verticalCenter: parent.verticalCenter
            wrapMode: Text.WordWrap
            horizontalAlignment: Text.AlignLeft
            text: root.searching ? I18n.tr("Search results") : root.pageLabels[root.currentIndex]
            font.pixelSize: Theme.fontSizeXXLarge
            color: Theme.surfaceText
        }
    }

    Item {
        id: pagesHost

        anchors.top: pageHeader.bottom
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.bottom: parent.bottom
        clip: true

        Repeater {
            id: pages

            model: root.pageComponents.length

            Loader {
                id: pageLoader

                required property int index
                readonly property bool current: root.currentIndex === index

                width: pagesHost.width
                height: pagesHost.height
                y: current ? 0 : pagesHost.height
                active: current || root.searching
                enabled: current && !root.searching
                visible: !(current && root.searching)
                sourceComponent: root.pageComponents[index]
                onLoaded: rebuild.restart()
            }
        }
    }

    Rectangle {
        anchors.fill: pagesHost
        visible: root.searching
        color: "transparent"
        clip: true

        DSettings.SettingsPage {
            id: resultsPage

            StyledText {
                visible: root.results.length === 0
                width: parent.width
                text: I18n.tr("No results")
                font.pixelSize: Theme.fontSizeMedium
                color: Theme.surfaceVariantText
                horizontalAlignment: Text.AlignLeft
            }

            DSettings.SettingsGroup {
                Repeater {
                    model: root.results

                    DSettings.SettingsRow {
                        required property var modelData

                        clickable: true
                        showChevron: true
                        title: modelData.title
                        subtitle: modelData.where
                        onClicked: root.resultPicked(modelData.page, modelData.row)
                    }
                }
            }
        }
    }

    Component {
        id: gamesPage
        GamesPage {}
    }

    Component {
        id: backupsPage
        BackupsPage {}
    }

    Component {
        id: systemPage
        SystemPage {}
    }

    Component {
        id: controlsPage
        ControlsPage {}
    }

    Component {
        id: artworkPage
        ArtworkPage {}
    }

    Component {
        id: runnersPage
        RunnersPage {}
    }

    Component {
        id: appearancePage
        AppearancePage {}
    }

    Component {
        id: aboutPage
        AboutPage {}
    }
}
