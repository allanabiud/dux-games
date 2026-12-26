pragma Singleton
pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Wayland
import qs.Common
import qs.DCommon.FileBrowser
import qs.Services

Singleton {
    id: root

    property var games: []
    property var running: ({})
    property bool loaded: false
    // Whether there is a Steam that games can be added to.
    property bool hasSteam: false
    property double now: Date.now()
    // When each game was asked to quit. Some take seconds to save, or crash on the way out.
    property var stopAsked: ({})
    property double clock: 0
    readonly property int stopPatience: 6000
    // A fullscreen launcher keeps the focus on some compositors, so new windows get it handed over for a while.
    property double focusUntil: 0
    property double launchedAt: 0
    // The games asked to start that the backend has not answered for yet, which can take a while the first time.
    property var launching: ({})
    // The game the window was closed for, when it opens again.
    readonly property string selected: Quickshell.env("DGAMES_SELECTED") ?? ""

    function find(id) {
        return games.find(game => game.id === id) ?? null;
    }

    readonly property var collections: [...new Set([].concat(...games.map(game => game.collections ?? [])))].sort((a, b) => a.localeCompare(b))

    function isIn(game, collection) {
        return game?.collections?.includes(collection) === true;
    }

    function toggleCollection(game, collection) {
        const current = find(game.id)?.collections ?? [];
        call("games.setCollections", {
            "id": game.id,
            "names": current.includes(collection) ? current.filter(name => name !== collection) : [...current, collection]
        });
    }

    function setFavorite(game, favorite) {
        call("games.favorite", {
            "id": game.id,
            "favorite": favorite
        });
    }

    function isWindows(game) {
        return game?.platform === "windows";
    }

    // The other launcher a game only starts through, or nothing.
    function launcherName(game) {
        return launcherNames[game?.launcher?.split(":")[0]] ?? "";
    }

    readonly property var launcherNames: ({
            "lutris": "Lutris",
            "steam": "Steam",
            "heroic": "Heroic"
        })

    function duration(seconds) {
        const minutes = Math.floor(seconds / 60);
        return minutes < 60 ? I18n.tr("%1 min").arg(minutes) : I18n.tr("%1 h %2 min").arg(Math.floor(minutes / 60)).arg(minutes % 60);
    }

    // Patches, Wine's settings and the like, which open windows of their own. Winetricks doesn't.
    readonly property bool toolOpen: Object.keys(running).some(id => id.startsWith("tool-") && !(Components.working && id === Components.toolId))

    function isRunning(id) {
        return running[id] !== undefined;
    }

    // Reports failures itself; callback only runs when the call worked, finished always.
    function call(method, params, callback, finished) {
        Backend.call(method, params, result => {
            finished?.();
            if (result.error) {
                ToastService.show(result.error, {
                    "duration": 6000
                });
                return;
            }
            callback?.(result);
        });
    }

    signal removeAsked(var game)
    signal systemAsked

    function launch(game, makeExecutable) {
        if (find(game.id)?.gone) {
            ToastService.show(game.launcher ? I18n.tr("%1 is not installed in %2 any more").arg(game.name).arg(launcherName(game)) : I18n.tr("%1 is not where it was").arg(game.name), {
                "duration": 6000,
                "actionLabel": I18n.tr("Remove"),
                "action": () => root.removeAsked(game)
            });
            return;
        }
        launchedAt = Date.now();
        launching = Object.assign({}, launching, {
            [game.id]: true
        });
        call("games.launch", {
            "id": game.id,
            "makeExecutable": makeExecutable === true
        }, result => {
            if (game.launcher && !result.needsExecutable)
                ToastService.info(I18n.tr("Asked %1 to start %2").arg(root.launcherName(game)).arg(game.name));
            if (result.missing32)
                ToastService.show(I18n.tr("%1 is a 32-bit game, and the 32-bit graphics drivers are missing").arg(game.name), {
                    "duration": 8000,
                    "actionLabel": I18n.tr("Settings"),
                    "action": () => root.systemAsked()
                });
            if (!result.needsExecutable) {
                focusUntil = Date.now() + 120000;
                if (result.settingUp)
                    ToastService.show(game.steamRuntime && !root.isWindows(game) ? I18n.tr("Getting the Steam runtime for %1. This takes a while the first time.").arg(game.name) : I18n.tr("Setting up the prefix for %1. This takes longer the first time.").arg(game.name), {
                        "duration": 6000
                    });
                return;
            }
            ToastService.show(I18n.tr("%1 is not marked as executable").arg(game.name), {
                "actionLabel": I18n.tr("Allow and play"),
                "action": () => root.launch(game, true)
            });
        }, () => {
            const left = Object.assign({}, root.launching);
            delete left[game.id];
            root.launching = left;
        });
    }

    function isLaunching(id) {
        return launching[id] === true;
    }

    // Says so when a game ends right after it started, unless it was asked to stop. The ones of other launchers end
    // as soon as the launcher has them.
    function noteQuickEnd(id) {
        const game = find(id);
        if (!game || game.launcher || stopAsked[id] !== undefined)
            return;
        ToastService.show(I18n.tr("%1 closed right after it started").arg(game.name), {
            "duration": 8000,
            "actionLabel": I18n.tr("Logs"),
            "action": () => root.systemAsked()
        });
    }

    function canForce(id) {
        return stopAsked[id] !== undefined && clock - stopAsked[id] > stopPatience;
    }

    function isStopping(id) {
        return stopAsked[id] !== undefined && !canForce(id);
    }

    function stop(game, force) {
        clock = Date.now();
        stopAsked = Object.assign({}, stopAsked, {
            [game.id]: clock
        });
        call("games.stop", {
            "id": game.id,
            "force": force === true
        });
    }

    function toggle(game) {
        if (isLaunching(game.id))
            return;
        if (!isRunning(game.id))
            launch(game);
        else if (!isStopping(game.id))
            stop(game, canForce(game.id));
    }

    Timer {
        interval: 500
        repeat: true
        running: Object.keys(root.stopAsked).length > 0
        onTriggered: root.clock = Date.now()
    }

    Connections {
        target: ToplevelManager.toplevels

        function onObjectInsertedPost(toplevel) {
            if (Date.now() > root.focusUntil || Object.keys(root.running).length === 0)
                return;
            handover.toplevel = toplevel;
            handover.restart();
        }
    }

    Timer {
        id: handover

        property var toplevel: null

        interval: 80
        onTriggered: {
            // Only from our own window: whoever moved on to something else is left alone.
            if (toplevel && ToplevelManager.activeToplevel?.appId === "io.github.allanabiud.DuxGames" && toplevel !== ToplevelManager.activeToplevel)
                toplevel.activate();
            toplevel = null;
        }
    }

    // Wine's own settings when there is no path.
    function runTool(game, path) {
        call("games.tool", {
            "id": game.id,
            "path": path || ""
        }, result => {
            if (result.settingUp)
                ToastService.show(I18n.tr("Setting up the prefix for %1. This takes longer the first time.").arg(game.name), {
                    "duration": 6000
                });
        });
    }

    function pickTool(game) {
        call("dialog.open", {
            "title": I18n.tr("Choose what to run"),
            "dir": game.dir
        }, result => {
            if (result.path)
                runTool(game, result.path);
        });
    }

    signal steamCloseNeeded(var game, bool listed)

    // Steam only takes over the change while it is closed.
    function setInSteam(game, listed, closeSteam) {
        if (closeSteam)
            ToastService.show(I18n.tr("Restarting Steam…"), {
                "duration": 6000
            });
        call(listed ? "steam.add" : "steam.remove", {
            "id": game.id,
            "closeSteam": closeSteam === true
        }, result => {
            if (result.steamOpen)
                steamCloseNeeded(game, listed);
            else
                ToastService.info(listed ? I18n.tr("%1 is up to date in Steam").arg(game.name) : I18n.tr("%1 is no longer in Steam").arg(game.name));
        });
    }

    function setHidden(game, hidden) {
        call("games.hide", {
            "id": game.id,
            "hidden": hidden
        }, () => ToastService.info(hidden ? I18n.tr("%1 is hidden").arg(game.name) : I18n.tr("%1 is back in the library").arg(game.name)));
    }

    function playtime(game) {
        if ((game.playtime || 0) < 60)
            return game.lastPlayed ? I18n.tr("Under a minute") : I18n.tr("Not played yet");
        return duration(game.playtime);
    }

    // A time of day in the time format of the settings.
    // The patterns of the date and time formats in the settings. Language default and relative are left out.
    readonly property var datePatterns: ({
            "dmy": "dd/MM/yyyy",
            "mdy": "MM/dd/yyyy",
            "iso": "yyyy-MM-dd",
            "isoSeconds": "yyyy-MM-dd",
            "dMonY": "d MMM yyyy",
            "monDY": "MMM d, yyyy"
        })
    readonly property var timePatterns: ({
            "24h": "HH:mm",
            "12h": "h:mm AP",
            "24hSeconds": "HH:mm:ss",
            "12hSeconds": "h:mm:ss AP"
        })

    // A time of day in the time format of the settings.
    function time(date) {
        date = new Date(date);
        const pattern = timePatterns[SettingsData.clockFormat];
        return pattern ? date.toLocaleTimeString(Qt.locale(), pattern) : date.toLocaleTimeString(Qt.locale(), Locale.ShortFormat);
    }

    // A day in the date format of the settings.
    function day(date) {
        date = new Date(date);
        const format = SettingsData.dateFormat;
        const days = format === "relative" ? FileFormat.daysBefore(date, new Date(now)) : -1;
        switch (true) {
        case datePatterns[format] !== undefined:
            return date.toLocaleDateString(Qt.locale(), datePatterns[format]);
        case days === 0:
            return I18n.tr("Today");
        case days === 1:
            return I18n.tr("Yesterday");
        case days > 1 && days < 7:
            return date.toLocaleDateString(Qt.locale(), "dddd");
        }
        return date.toLocaleDateString(Qt.locale(), Locale.ShortFormat);
    }

    // A day and time in the formats of the settings. ISO dates go with 24-hour times.
    function dateTime(date) {
        date = new Date(date);
        switch (SettingsData.dateFormat) {
        case "iso":
            return Qt.formatDateTime(date, "yyyy-MM-dd HH:mm");
        case "isoSeconds":
            return Qt.formatDateTime(date, "yyyy-MM-dd HH:mm:ss");
        }
        return I18n.tr("%1, %2", "a day and a time of day").arg(day(date)).arg(time(date));
    }

    function lastPlayed(game) {
        return game.lastPlayed ? dateTime(game.lastPlayed * 1000) : I18n.tr("Never");
    }

    function summary(game) {
        return game.lastPlayed ? I18n.tr("%1 played · %2").arg(playtime(game)).arg(lastPlayed(game)) : playtime(game);
    }

    Component.onCompleted: {
        Backend.subscribe("quickEnd", ended => root.noteQuickEnd(ended.id));
        Backend.subscribe("games", state => {
            root.now = Date.now();
            root.games = state.games || [];
            root.running = state.running || {};
            root.hasSteam = state.steam === true;
            const asked = Object.assign({}, root.stopAsked);
            for (const id in asked) {
                if (root.running[id] === undefined)
                    delete asked[id];
            }
            root.stopAsked = asked;
            root.loaded = true;
        });
    }
}
