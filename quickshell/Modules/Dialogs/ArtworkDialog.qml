pragma ComponentBehavior: Bound

import QtQuick
import Quickshell.Widgets
import qs.Common
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

OverlayDialog {
    id: root

    property string gameId: ""
    property int sgdbId: 0
    property var matches: []
    property var images: []
    property string kind: "grid"
    property bool loading: false
    property string applying: ""
    property string failure: ""
    // Answers that arrive after the user moved on are dropped.
    property int request: 0
    readonly property var game: Games.find(gameId)
    // The editor this was opened from, which keeps what is picked until the game is saved.
    property var draft: null
    readonly property string chosen: draft?.artOf(kind)?.url ?? ""
    readonly property var kinds: ["grid", "hero", "logo", "icon"]
    readonly property var ratios: ({
            "grid": 1.5,
            "hero": 0.36,
            "logo": 0.5,
            "icon": 1
        })

    signal settingsRequested

    function show(target) {
        draft = null;
        start(target.id, target.name, target.sgdbId || 0);
    }

    function showFor(editor, wanted) {
        draft = editor;
        start(editor.game.id || "", editor.gameName, editor.sgdbId, wanted);
    }

    function start(id, name, match, wanted) {
        gameId = id;
        sgdbId = match;
        matches = [];
        images = [];
        kind = wanted ?? "grid";
        searchField.text = name;
        open();
        search();
    }

    function ask(method, params, handle) {
        const id = ++request;
        loading = true;
        failure = "";
        Backend.call(method, params, result => {
            if (id !== root.request)
                return;
            root.loading = false;
            root.failure = result.error || "";
            if (!result.error)
                handle(result);
        });
    }

    function search() {
        images = [];
        ask("art.search", {
            "term": searchField.text
        }, result => {
            root.matches = result.matches || [];
            if (!root.matches.some(match => match.id === root.sgdbId))
                root.sgdbId = root.matches[0]?.id ?? 0;
            root.loadImages();
        });
    }

    function turnPage(delta) {
        kind = kinds[(kinds.indexOf(kind) + delta + kinds.length) % kinds.length];
        loadImages();
    }

    function loadImages() {
        images = [];
        if (sgdbId === 0)
            return;
        ask("art.images", {
            "sgdbId": sgdbId,
            "kind": kind
        }, result => root.images = result.images || []);
    }

    function apply(image) {
        if (draft) {
            draft.pick(kind, image, sgdbId);
            return;
        }
        applying = image.url;
        Games.call("art.apply", {
            "id": gameId,
            "kind": kind,
            "sgdbId": sgdbId,
            "url": image.url
        }, () => ToastService.info(I18n.tr("Artwork updated")));
    }

    function matchLabel(match) {
        const year = match.release_date ? new Date(match.release_date * 1000).getFullYear() : 0;
        return year ? `${match.name} (${year})` : match.name;
    }

    title: draft && !draft.gameName ? I18n.tr("Artwork") : I18n.tr("Artwork for %1").arg(draft?.gameName ?? game?.name ?? "")
    showCancel: !draft
    cancelText: I18n.tr("Close")
    onClosed: draft?.returnFromArtwork()
    maximumWidth: 760

    Connections {
        target: Games
        function onGamesChanged() {
            root.applying = "";
        }
    }

    DSearchField {
        id: searchField
        width: parent.width
        placeholderText: I18n.tr("Search SteamGridDB")
        onAccepted: root.search()
    }

    DDropdown {
        dropdownWidth: parent.width
        visible: root.matches.length > 0
        options: root.matches.map(match => root.matchLabel(match))
        optionValues: root.matches.map(match => String(match.id))
        Binding on currentValue {
            value: String(root.sgdbId)
        }
        onValueChanged: value => {
            const picked = root.matches.find(match => String(match.id) === value);
            if (!picked)
                return;
            root.sgdbId = picked.id;
            root.draft?.useMatch(picked.id);
            root.loadImages();
        }
    }

    Row {
        spacing: Theme.spacingS

        PadButton {
            anchors.verticalCenter: parent.verticalCenter
            visible: Gamepad.hinting
            text: Gamepad.labels.previous
        }

        DButtonGroup {
            anchors.verticalCenter: parent.verticalCenter
            model: [I18n.tr("Cover"), I18n.tr("Banner"), I18n.tr("Logo"), I18n.tr("Icon")]
            currentIndex: root.kinds.indexOf(root.kind)
            onSelectionChanged: (index, selected) => {
                if (!selected)
                    return;
                root.kind = root.kinds[index];
                root.loadImages();
            }
        }

        PadButton {
            anchors.verticalCenter: parent.verticalCenter
            visible: Gamepad.hinting
            text: Gamepad.labels.next
        }
    }

    Item {
        width: parent.width
        height: 360

        DGridView {
            id: grid

            anchors.fill: parent
            clip: true
            cellWidth: Math.floor(width / (root.kind === "hero" ? 2 : 4))
            cellHeight: Math.round((cellWidth - Theme.spacingS) * root.ratios[root.kind]) + Theme.spacingS
            model: root.images
            activeFocusOnTab: count > 0 || activeFocus
            keyNavigationEnabled: true
            onCurrentIndexChanged: revealIndex(currentIndex)
            Keys.onReturnPressed: {
                if (currentIndex >= 0 && root.applying === "")
                    root.apply(root.images[currentIndex]);
            }

            delegate: Item {
                id: option

                required property var modelData
                required property int index

                width: grid.cellWidth
                height: grid.cellHeight

                ClippingRectangle {
                    anchors.fill: parent
                    anchors.margins: Theme.spacingXS
                    radius: Theme.cornerRadiusM
                    color: Theme.surfaceContainerHighest

                    Image {
                        anchors.fill: parent
                        source: option.modelData.thumb
                        fillMode: root.kind === "grid" || root.kind === "hero" ? Image.PreserveAspectCrop : Image.PreserveAspectFit
                        asynchronous: true
                    }

                    StateLayer {
                        disabled: root.applying !== ""
                        Accessible.name: I18n.tr("Use this artwork")
                        onClicked: root.apply(option.modelData)
                    }

                    DLoadingIndicator {
                        anchors.centerIn: parent
                        visible: root.applying === option.modelData.url
                        contained: true
                    }

                    Rectangle {
                        anchors.right: parent.right
                        anchors.top: parent.top
                        anchors.margins: Theme.spacingXS
                        width: Theme.iconSize
                        height: width
                        radius: Theme.fullRadius(width, height)
                        color: Theme.primary
                        visible: root.chosen === option.modelData.url

                        DIcon {
                            anchors.centerIn: parent
                            name: "check"
                            size: Theme.iconSizeSmall
                            color: Theme.onPrimary
                        }
                    }
                }

                Rectangle {
                    anchors.fill: parent
                    radius: Theme.cornerRadiusM + Theme.spacingXS
                    color: "transparent"
                    border.width: 2
                    border.color: Theme.primary
                    visible: grid.activeFocus && grid.currentIndex === option.index
                }
            }
        }

        DLoadingIndicator {
            anchors.centerIn: parent
            visible: root.loading
        }

        StyledText {
            anchors.centerIn: parent
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            visible: !root.loading && root.images.length === 0
            text: root.failure || (root.sgdbId === 0 ? I18n.tr("No game with this name on SteamGridDB") : I18n.tr("Nothing of this type yet"))
            color: root.failure ? Theme.error : Theme.surfaceVariantText
            wrapMode: Text.Wrap
        }
    }

    actions: [
        DButton {
            variant: "text"
            visible: root.draft ? root.draft.hasArt(root.kind) : !!root.game?.art?.[root.kind]
            text: root.draft ? I18n.tr("Use none") : I18n.tr("Remove current")
            onClicked: {
                if (root.draft) {
                    root.draft.pick(root.kind, {
                        "url": "",
                        "thumb": ""
                    }, root.draft.sgdbId);
                    return;
                }
                Games.call("art.clear", {
                    "id": root.gameId,
                    "kind": root.kind
                });
            }
        },
        DButton {
            visible: root.draft !== null
            text: I18n.tr("Done")
            onClicked: root.close()
        }
    ]
}
