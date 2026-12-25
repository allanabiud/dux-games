pragma Singleton
pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import qs.Common
import qs.Services

// What runs Windows games. Only subscribes when something shows it.
Singleton {
    id: root

    property var runners: []
    // The choices that follow the newest installed build of a project, then the builds themselves.
    property var latest: []
    readonly property var choices: [...latest, ...runners].map(runner => runner.id)
    // What games without a runner of their own start with, and what that is when nothing was chosen.
    property string standard: ""
    property string automatic: ""
    property string chosen: ""
    property bool vulkan: true
    // Whether 32-bit games can draw, and what to install for that.
    property var graphics: ({
            "openGL32": true,
            "vulkan32": true,
            "packages": ""
        })
    property bool loaded: false
    property var umu: ({
            "from": "system",
            "python": true
        })
    property var dxvk: ({
            "usable": false,
            "downloaded": false,
            "progress": -1
        })
    property var builds: []
    property bool loadingBuilds: false
    property string buildsFailure: ""

    function take(state) {
        runners = state.runners;
        latest = state.latest ?? [];
        standard = state.default;
        automatic = state.automatic;
        chosen = state.chosen;
        vulkan = state.vulkan;
        graphics = state.graphics ?? graphics;
        dxvk = state.dxvk ?? dxvk;
        umu = state.umu ?? umu;
        loaded = true;
    }

    // Wine and Proton come and go outside the app too.
    function refresh() {
        Backend.call("runners.list", {}, result => {
            if (!result.error)
                root.take(result);
        });
    }

    function loadBuilds() {
        if (loadingBuilds)
            return;
        loadingBuilds = true;
        buildsFailure = "";
        Backend.call("runners.available", {}, result => {
            root.loadingBuilds = false;
            root.buildsFailure = result.error || "";
            if (!result.error)
                root.builds = result.builds;
        });
    }

    // updateFor is the newest build of the runner's project when the runner is an older one downloaded here.
    function updateFor(runner) {
        if (!runner.project)
            return null;
        const newest = builds.find(build => build.newest && build.project === runner.project);
        return newest && newest.name !== runner.name ? newest : null;
    }

    // updateLatest gets the newest build of a project for its latest runner, which follows it from then on.
    function updateLatest(project) {
        Games.call("runners.updateLatest", {
            "project": project
        });
    }

    function update(runner) {
        Games.call("runners.update", {
            "id": runner.id
        });
    }

    function getDXVK() {
        Games.call("runners.getDXVK", {}, () => ToastService.info(I18n.tr("DXVK is ready")));
    }

    function removeDXVK() {
        Games.call("runners.removeDXVK", {});
    }

    function label(id) {
        if (id.startsWith("latest:")) {
            const choice = latest.find(entry => entry.id === id);
            const project = id.slice("latest:".length);
            return choice ? I18n.tr("%1 (Latest)").arg(project) : I18n.tr("%1 (Latest, none installed)").arg(project);
        }
        return runners.find(runner => runner.id === id)?.name ?? I18n.tr("%1 (missing)").arg(id.split("/").pop());
    }

    // What the game starts with, whether chosen for it or not.
    function nameFor(game) {
        if (!loaded)
            return "";
        const id = game.runner || standard;
        return id ? label(id) : I18n.tr("Nothing installed");
    }

    Component.onCompleted: Backend.subscribe("runners", state => root.take(state))
}
