import QtQuick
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
    // Another launcher starts this one, with its own settings.
    readonly property string launcher: game.launcher || ""
    readonly property bool windows: Games.isWindows(game) && launcher === ""
    property bool useFixes: true
    property bool steamRuntime: false
    property bool useDXVK: true
    // What Proton knows the game as, null until the answer is there.
    property var known: null
    readonly property string fixesFor: opened && tab === "windows" ? JSON.stringify([gameName, execField.text.trim(), runnerRow.runner]) : ""

    onFixesForChanged: {
        const asked = fixesFor;
        if (asked === "")
            return;
        const [name, exec, runner] = JSON.parse(asked);
        Backend.call("games.fixes", {
            "name": name,
            "exec": exec,
            "runner": runner
        }, result => {
            if (asked === root.fixesFor)
                root.known = result.error ? null : result;
        });
    }

    // What a game can be started with, and which of it this one uses.
    readonly property var toolRows: [["mangohud", "MangoHud", I18n.tr("Shows the frame rate and temperatures")], ["gamemode", "GameMode", I18n.tr("Sets the system up for speed while you play")], ["gamescope", "gamescope", I18n.tr("Scales the picture and limits the frame rate")]]
    property var launchTools: null
    property var tools: []

    function toolProblem(tool) {
        if (!launchTools)
            return "";
        if (!launchTools.installed[tool])
            return I18n.tr("Not installed");
        return tool === "gamescope" && !launchTools.vulkan ? I18n.tr("Needs Vulkan, which this graphics card doesn't have") : "";
    }

    function setTool(tool, on) {
        tools = on ? [...tools, tool] : tools.filter(entry => entry !== tool);
        if (on && tool === "gamescope" && gamescopeField.text.trim() === "")
            gamescopeField.text = "-f";
    }

    // Set while the game comes from an installer that just ran.
    property bool installed: false
    readonly property bool complete: nameField.text.trim() !== "" && (launcher !== "" || execField.text.trim() !== "")

    property string tab: "game"
    readonly property var tabs: [
        {
            "key": "game",
            "label": I18n.tr("Game"),
            "icon": "stadia_controller"
        },
        ...(windows ? [
                {
                    "key": "windows",
                    "label": I18n.tr("Windows"),
                    "icon": "window"
                }
            ] : []), ...(launcher ? [] : [
                {
                    "key": "launch",
                    "label": I18n.tr("Launch"),
                    "icon": "terminal"
                },
                {
                    "key": "performance",
                    "label": I18n.tr("Performance"),
                    "icon": "speed"
                }
            ])]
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

    // Gets the focus back once the choices are closed.
    property Item openedTile: null

    signal artworkRequested(string kind)

    function chooseArt(tile) {
        openedTile = tile;
        artworkRequested(tile.kind);
    }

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
            openedTile?.forceActiveFocus(Qt.TabFocusReason);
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

    function addInstalled(install, choice) {
        load({
            "platform": install.platform,
            "icon": choice?.icon ?? "",
            "name": install.name,
            "exec": choice?.exec ?? "",
            "args": choice?.args ?? "",
            "dir": choice?.dir ?? install.dir,
            "runner": install.runner,
            "prefix": install.prefix
        });
        installed = true;
        nameField.forceActiveFocus();
    }

    function create(platform) {
        load({
            "platform": platform
        });
        execField.forceActiveFocus();
    }

    function createFrom(platform, path) {
        create(platform);
        execField.text = path;
    }

    function edit(existing) {
        load(existing);
        nameField.forceActiveFocus();
    }

    function load(next) {
        game = next;
        installed = false;
        failure = "";
        nameField.text = next.name || "";
        execField.text = next.exec || "";
        argsField.text = next.args || "";
        dirField.text = next.dir || "";
        prefixField.text = next.prefix || "";
        runnerRow.runner = next.runner || "";
        dlls.load(next.dlls || {});
        useFixes = next.noFixes !== true;
        steamRuntime = next.steamRuntime === true;
        useDXVK = next.noDxvk !== true;
        known = null;
        wrapperField.text = next.wrapper || "";
        gamescopeField.text = next.gamescope || "";
        tools = next.tools || [];
        Backend.call("games.launchTools", {}, result => {
            if (!result.error)
                root.launchTools = result;
        });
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
            tab = "launch";
            failure = I18n.tr("Variable names use letters, digits and underscores, and don't start with a digit.");
            return;
        }
        if (!dlls.valid) {
            tab = "windows";
            failure = I18n.tr("DLL names use letters, digits, dots, dashes and underscores.");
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
                "launcher": launcher,
                "icon": game.icon || "",
                "runner": runnerRow.runner,
                "prefix": prefixField.text.trim(),
                "dlls": dlls.collect(),
                "noFixes": !useFixes,
                "steamRuntime": !windows && steamRuntime,
                "noDxvk": !useDXVK,
                "wrapper": wrapperField.text.trim(),
                "tools": tools,
                "gamescope": gamescopeField.text.trim()
            },
            "installed": installed,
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
    maximumWidth: 860
    acceptEnabled: complete

    component Pane: Column {
        property string key: ""

        width: parent?.width ?? 0
        spacing: Theme.spacingL
        visible: root.tab === key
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

    SidePanes {
        id: panes

        // Taller than other dialogs where it fits, for a larger cover.
        height: Math.max(root.paneHeight, Math.min(root.paneHeight + 36, root.height - 190))
        framed: false
        tabs: root.tabs
        current: root.tab
        onPicked: key => root.tab = key

        header: ArtworkTile {
            anchors.horizontalCenter: parent?.horizontalCenter
            width: Math.round(height / 1.5)
            height: Math.round(Math.max(120, Math.min(panes.headerRoom, panes.sideWidth * 1.5)))
            editor: root
            kind: "grid"
            label: I18n.tr("Cover")
        }

        PaneScroll {
            shown: root.tab

            Pane {
                key: "game"

                DialogSection {
                    title: I18n.tr("Details")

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
                        visible: root.launcher === ""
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
                }

                DialogSection {
                    title: I18n.tr("Artwork")

                    Row {
                        id: art

                        readonly property real side: Math.round(width * 0.3)

                        width: parent.width
                        height: 156
                        spacing: Theme.spacingS

                        ArtworkTile {
                            id: cover
                            visible: !panes.wide
                            width: 104
                            height: parent.height
                            editor: root
                            kind: "grid"
                            label: I18n.tr("Cover")
                        }

                        ArtworkTile {
                            width: parent.width - art.side - art.spacing - (cover.visible ? cover.width + art.spacing : 0)
                            height: parent.height
                            editor: root
                            kind: "hero"
                            label: I18n.tr("Banner")
                        }

                        Column {
                            width: art.side
                            spacing: art.spacing

                            ArtworkTile {
                                width: parent.width
                                height: (art.height - art.spacing) / 2
                                editor: root
                                kind: "logo"
                                label: I18n.tr("Logo")
                                crop: false
                            }

                            ArtworkTile {
                                width: parent.width
                                height: (art.height - art.spacing) / 2
                                editor: root
                                kind: "icon"
                                label: I18n.tr("Icon")
                                crop: false
                            }
                        }
                    }
                }
            }

            Pane {
                key: "windows"

                DialogSection {
                    title: I18n.tr("Runner")

                    SettingsGroup {
                        RunnerRow {
                            id: runnerRow
                        }

                        SettingsToggleRow {
                            text: I18n.tr("Game fixes")
                            description: {
                                if (!root.known)
                                    return "";
                                if (!root.known.proton)
                                    return I18n.tr("Only with Proton");
                                return root.known.fixes.found ? I18n.tr("Known for %1").arg(root.known.fixes.title) : I18n.tr("None known for this game");
                            }
                            checked: root.useFixes
                            enabled: root.known?.proton === true
                            onToggled: on => root.useFixes = on
                        }

                        SettingsToggleRow {
                            text: I18n.tr("DXVK")
                            description: {
                                if (!root.known)
                                    return "";
                                if (root.known.proton)
                                    return I18n.tr("Part of Proton");
                                return root.known.vulkan ? I18n.tr("Direct3D through Vulkan") : I18n.tr("Needs Vulkan");
                            }
                            checked: root.useDXVK && root.known?.vulkan !== false
                            enabled: root.known?.vulkan === true && root.known?.proton === false
                            onToggled: on => root.useDXVK = on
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

                DialogSection {
                    title: I18n.tr("DLL overrides")
                    headerActions: DButton {
                        variant: "text"
                        iconName: "add"
                        text: I18n.tr("Add")
                        onClicked: dlls.add()
                    }

                    SettingsGroup {
                        DllList {
                            id: dlls
                            width: parent.width
                            emptyText: I18n.tr("None. Some mods and patches ask for these, such as winhttp.")
                        }
                    }
                }
            }

            Pane {
                key: "launch"

                DialogSection {
                    title: I18n.tr("Launch options")

                    SettingsGroup {
                        visible: !root.windows

                        SettingsToggleRow {
                            text: I18n.tr("Steam runtime")
                            description: Runners.umu.python || Runners.umu.from === "system" ? I18n.tr("For games that don't open. Downloaded the first time.") : I18n.tr("Needs Python")
                            checked: root.steamRuntime
                            enabled: checked || Runners.umu.python || Runners.umu.from === "system"
                            onToggled: on => root.steamRuntime = on
                        }
                    }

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

                    DTextField {
                        id: wrapperField
                        width: parent.width
                        outlined: true
                        labelText: I18n.tr("Command in front of the game")
                        onAccepted: root.submit()
                    }
                }

                DialogSection {
                    title: I18n.tr("Environment variables")
                    headerActions: DButton {
                        variant: "text"
                        iconName: "add"
                        text: I18n.tr("Add")
                        onClicked: variables.add()
                    }

                    SettingsGroup {
                        VariableList {
                            id: variables
                            width: parent.width
                            emptyText: I18n.tr("None. The game gets these when it starts.")
                        }
                    }
                }
            }

            Pane {
                key: "performance"

                DialogSection {
                    title: I18n.tr("Performance")

                    SettingsGroup {
                        Repeater {
                            model: root.toolRows

                            SettingsToggleRow {
                                required property var modelData
                                readonly property string problem: root.toolProblem(modelData[0])

                                text: modelData[1]
                                description: problem || modelData[2]
                                checked: root.tools.includes(modelData[0])
                                enabled: checked || root.launchTools !== null && problem === ""
                                onToggled: on => root.setTool(modelData[0], on)
                            }
                        }
                    }

                    DTextField {
                        id: gamescopeField
                        width: parent.width
                        visible: root.tools.includes("gamescope")
                        outlined: true
                        labelText: I18n.tr("gamescope options")
                        onAccepted: root.submit()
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
