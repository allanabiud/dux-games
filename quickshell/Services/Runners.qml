pragma Singleton
pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import qs.Common
import qs.Services

// What can run Windows games. Looked up when something shows it, since Wine and Proton come and go outside the app.
Singleton {
    id: root

    property var runners: []
    property string standard: ""
    property bool loaded: false

    function refresh() {
        Backend.call("runners.list", {}, result => {
            if (result.error)
                return;
            root.runners = result.runners;
            root.standard = result.default;
            root.loaded = true;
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
}
