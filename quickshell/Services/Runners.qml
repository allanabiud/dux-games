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
    // What games without a runner of their own start with, and what that is when nothing was chosen.
    property string standard: ""
    property string automatic: ""
    property string chosen: ""
    property bool vulkan: true
    property bool loaded: false
    property var builds: []
    property bool loadingBuilds: false
    property string buildsFailure: ""

    function take(state) {
        runners = state.runners;
        standard = state.default;
        automatic = state.automatic;
        chosen = state.chosen;
        vulkan = state.vulkan;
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

    function label(id) {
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
