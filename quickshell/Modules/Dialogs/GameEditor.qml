import QtQuick
import Quickshell.Widgets
import qs.Common
import qs.DCommon.Settings
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

OverlayDialog {
    id: root

    property var game: ({})
    property string failure: ""
    readonly property bool isNew: !game.id
    readonly property bool windows: Games.isWindows(game)
    readonly property string automatic: "automatic"
    property string runner: automatic
    readonly property bool complete: nameField.text.trim() !== "" && execField.text.trim() !== ""

    property string tab: "game"
    readonly property var tabs: [
        {
            "key": "game",
            "text": I18n.tr("Game")
        },
        ...(windows ? [
            {
                "key": "windows",
                "text": I18n.tr("Windows")
            }
        ] : []),
        {
            "key": "launch",
            "text": I18n.tr("Launch")
        },
        {
            "key": "environment",
            "text": I18n.tr("Environment")
        }
    ]
    readonly property int tabIndex: tabs.findIndex(entry => entry.key === tab)

    // What the user chose for each kind, with an empty address for none, and what a new game gets for the others.
    property var picks: ({})
    property var suggested: ({})
    property string suggestedFor: ""
    property int sgdbId: 0
    // Set once the user said which game on SteamGridDB it is, whatever the name.
    property bool matched: false
    property bool suggesting: false
    property int request: 0
    readonly property string gameName: nameField.text.trim()

    signal artworkRequested

    function artOf(kind) {
        return picks[kind] ?? (isNew ? suggested[kind] : null) ?? null;
    }

    function hasArt(kind) {
        return picks[kind] ? picks[kind].url !== "" : !!(artOf(kind) || Games.find(game.id)?.art?.[kind]);
    }

    function pick(kind, image, match) {
        if (image.url) {
            sgdbId = match;
            matched = true;
        }
        picks = Object.assign({}, picks, {
            [kind]: image
        });
    }

    function useMatch(match) {
        sgdbId = match;
        matched = true;
        suggest();
    }

    function returnFromArtwork() {
        if (opened)
            (artButton.visible ? artButton : narrowArtButton).forceActiveFocus();
    }

    // Asks for the artwork a new game would get, by its name or by the match that was picked.
    function suggest() {
        const name = gameName;
        const id = ++request;
        if (!isNew || !Artwork.hasKey || !matched && name.length < 2) {
            suggesting = false;
            suggested = {};
            return;
        }
        suggesting = true;
        Backend.call("art.suggest", {
            "name": name,
            "sgdbId": matched ? sgdbId : 0
        }, result => {
            if (id !== root.request)
                return;
            root.suggesting = false;
            root.suggested = result.art || {};
            root.suggestedFor = name;
            if (!root.matched)
                root.sgdbId = result.sgdbId || 0;
        });
    }

    function collectArt() {
        const current = isNew && (matched || suggestedFor === gameName) ? suggested : {};
        const all = Object.assign({}, current, picks);
        const urls = {};
        for (const kind in all)
            urls[kind] = all[kind].url;
        return urls;
    }

    Timer {
        id: typing
        interval: 600
        onTriggered: root.suggest()
    }

    onClosed: {
        typing.stop();
        request++;
    }

    function turnPage(delta) {
        tab = tabs[(tabIndex + delta + tabs.length) % tabs.length].key;
    }

    function create(platform) {
        load({
            "platform": platform
        });
        execField.forceActiveFocus();
    }

    function edit(existing) {
        load(existing);
        nameField.forceActiveFocus();
    }

    function load(next) {
        game = next;
        failure = "";
        nameField.text = next.name || "";
        execField.text = next.exec || "";
        argsField.text = next.args || "";
        dirField.text = next.dir || "";
        prefixField.text = next.prefix || "";
        runner = next.runner || automatic;
        if (windows)
            Runners.refresh();
        variables.load(next.env || {});
        picks = {};
        suggested = {};
        suggestedFor = "";
        suggesting = false;
        matched = false;
        sgdbId = next.sgdbId || 0;
        typing.stop();
        tab = "game";
        open();
    }

    // The folder usually carries the game's name: super-meat-boy/bin/start becomes Super Meat Boy.
    function nameFrom(path) {
        const folders = path.split("/").slice(1, -1).filter(part => !/^(bin(32|64)?|game|linux\w*|win(32|64|dows)?|binaries|x86(_64)?|x64|data)$/i.test(part));
        const folder = folders.length > 0 ? folders[folders.length - 1] : path.split("/").pop();
        return folder.replace(/[-_ ](win|windows|linux)(32|64)?$/i, "").replace(/[-_]+/g, " ").trim().replace(/(^|\s)\S/g, letter => letter.toUpperCase());
    }

    function submit() {
        if (!complete)
            return;
        if (!variables.valid) {
            tab = "environment";
            failure = I18n.tr("Variable names use letters, digits and underscores, and don't start with a digit.");
            return;
        }
        const art = collectArt();
        Backend.call("games.save", {
            "game": {
                "id": game.id || "",
                "name": nameField.text,
                "exec": execField.text.trim(),
                "args": argsField.text.trim(),
                "dir": dirField.text.trim(),
                "hidden": game.hidden === true,
                "env": variables.collect(),
                "platform": game.platform || "",
                "runner": runner === automatic ? "" : runner,
                "prefix": prefixField.text.trim()
            },
            "art": art,
            "sgdbId": matched || suggestedFor === gameName && isNew ? sgdbId : 0
        }, result => {
            if (result.error) {
                root.failure = result.error;
                return;
            }
            root.close();
        });
    }

    title: !isNew ? I18n.tr("Edit game") : windows ? I18n.tr("Add a Windows game") : I18n.tr("Add a Linux game")
    maximumWidth: 920
    acceptEnabled: complete

    component Pane: Column {
        property string key: ""

        width: parent.width
        spacing: Theme.spacingM
        visible: root.tab === key
    }

    Row {
        id: layout

        readonly property bool wide: width > 640

        width: parent.width
        spacing: Theme.spacingXL

        Column {
            id: side

            width: 208
            spacing: Theme.spacingM
            visible: layout.wide

            ClippingRectangle {
                width: parent.width
                height: Math.round(width * 1.5)
                radius: Theme.cornerRadiusL
                color: Theme.cardSurface

                GameArt {
                    anchors.fill: parent
                    game: root.isNew || root.picks.grid ? null : Games.find(root.game.id)
                    kind: "grid"
                    iconSize: 56
                    visible: preview.status !== Image.Ready
                }

                Image {
                    id: preview
                    anchors.fill: parent
                    source: root.artOf("grid")?.thumb ?? ""
                    fillMode: Image.PreserveAspectCrop
                    asynchronous: true
                    visible: status === Image.Ready
                }

                DLoadingIndicator {
                    anchors.centerIn: parent
                    visible: root.suggesting || preview.status === Image.Loading
                    contained: true
                }
            }

            DButton {
                id: artButton
                width: parent.width
                variant: "tonal"
                iconName: "image"
                text: I18n.tr("Change artwork")
                onClicked: root.artworkRequested()
            }

            Row {
                anchors.horizontalCenter: parent.horizontalCenter
                spacing: Theme.spacingS
                visible: root.isNew

                PlatformLogo {
                    anchors.verticalCenter: parent.verticalCenter
                    game: root.game
                    color: Theme.surfaceVariantText
                }

                StyledText {
                    text: root.windows ? I18n.tr("Windows game") : I18n.tr("Linux game")
                    color: Theme.surfaceVariantText
                }
            }
        }

        Column {
            width: parent.width - (side.visible ? side.width + parent.spacing : 0)
            spacing: Theme.spacingL

            Row {
                width: parent.width
                spacing: Theme.spacingS

                PadButton {
                    id: previousHint
                    anchors.verticalCenter: parent.verticalCenter
                    visible: Gamepad.inUse
                    text: Gamepad.labels.previous
                }

                DTabBar {
                    width: parent.width - (Gamepad.inUse ? previousHint.width + nextHint.width + parent.spacing * 2 : 0)
                    model: root.tabs
                    currentIndex: root.tabIndex
                    onTabClicked: index => root.tab = root.tabs[index].key
                }

                PadButton {
                    id: nextHint
                    anchors.verticalCenter: parent.verticalCenter
                    visible: Gamepad.inUse
                    text: Gamepad.labels.next
                }
            }

            Row {
                width: parent.width
                spacing: Theme.spacingS
                visible: root.failure !== ""

                DIcon {
                    id: failureIcon
                    name: "error"
                    size: Theme.iconSizeMedium
                    color: Theme.error
                }

                StyledText {
                    width: parent.width - failureIcon.width - parent.spacing
                    text: root.failure
                    color: Theme.error
                    wrapMode: Text.Wrap
                }
            }

            // As high as the cover, so that the dialog keeps its size from tab to tab.
            Item {
                width: parent.width
                height: Math.max(layout.wide ? 270 : 180, panes.height)

                Column {
                    id: panes

                    width: parent.width

                    Pane {
                        key: "game"

                        DTextField {
                            id: nameField
                            width: parent.width
                            outlined: true
                            labelText: I18n.tr("Name")
                            onTextChanged: {
                                if (root.isNew && !root.matched)
                                    typing.restart();
                            }
                            onAccepted: root.submit()
                        }

                        PathField {
                            id: execField
                            width: parent.width
                            label: root.windows ? I18n.tr("Windows executable") : I18n.tr("Executable, AppImage or start script")
                            dialogTitle: I18n.tr("Choose the file that starts the game")
                            startDir: root.game.dir || (SettingsData.gamesFolders[0] ?? "")
                            onAccepted: root.submit()
                            onPicked: path => {
                                dirField.text = path.slice(0, path.lastIndexOf("/")) || "/";
                                if (nameField.text.trim() === "")
                                    nameField.text = root.nameFrom(path);
                            }
                        }

                        DButton {
                            id: narrowArtButton
                            visible: !layout.wide
                            variant: "tonal"
                            iconName: "image"
                            text: I18n.tr("Change artwork")
                            onClicked: root.artworkRequested()
                        }
                    }

                    Pane {
                        key: "windows"

                        SettingsGroup {
                            SettingsDropdownRow {
                                text: I18n.tr("Runs with")
                                description: Runners.loaded && Runners.runners.length === 0 ? I18n.tr("Get a runner in the settings first") : ""
                                dropdownWidth: 260
                                optionValues: [root.automatic, ...Runners.runners.map(runner => runner.id), ...(root.runner === root.automatic || Runners.runners.some(runner => runner.id === root.runner) ? [] : [root.runner])]
                                options: optionValues.map(id => id !== root.automatic ? Runners.label(id) : Runners.standard ? I18n.tr("Default (%1)").arg(Runners.label(Runners.standard)) : I18n.tr("Default"))
                                currentValue: root.runner
                                onValueChanged: id => root.runner = id
                            }
                        }

                        PathField {
                            id: prefixField
                            width: parent.width
                            folder: true
                            label: I18n.tr("Windows prefix")
                            placeholder: I18n.tr("A new one for this game")
                            dialogTitle: I18n.tr("Choose the prefix folder")
                            onAccepted: root.submit()
                        }
                    }

                    Pane {
                        key: "launch"

                        DTextField {
                            id: argsField
                            width: parent.width
                            outlined: true
                            labelText: I18n.tr("Arguments")
                            onAccepted: root.submit()
                        }

                        PathField {
                            id: dirField
                            width: parent.width
                            folder: true
                            label: I18n.tr("Working folder")
                            placeholder: I18n.tr("The executable's own folder")
                            dialogTitle: I18n.tr("Choose the working folder")
                            onAccepted: root.submit()
                        }
                    }

                    Pane {
                        key: "environment"

                        VariableList {
                            id: variables
                            width: parent.width
                        }
                    }
                }
            }
        }
    }

    actions: [
        DButton {
            text: root.isNew ? I18n.tr("Add") : I18n.tr("Save")
            enabled: root.acceptEnabled
            onClicked: root.submit()
        }
    ]
}
