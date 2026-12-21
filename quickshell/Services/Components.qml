pragma Singleton
pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import qs.Common
import qs.Services

// What winetricks is adding to a prefix, or added last.
Singleton {
    id: root

    property var current: null
    readonly property bool working: current !== null && current.phase !== "ended"
    readonly property string toolId: current ? "tool-" + current.game : ""
    // Winetricks works through the names in their order, and gives up at the first that fails.
    readonly property string at: current?.names.find(name => !current.done.includes(name)) ?? ""
    readonly property bool failed: current !== null && !working && !current.stopped && at !== ""

    signal finished

    Component.onCompleted: Backend.subscribe("components", state => {
        const wasWorking = root.working;
        root.current = state.addition ?? null;
        if (!wasWorking || root.working)
            return;
        root.finished();
        if (root.failed)
            ToastService.show(I18n.tr("%1 could not be added").arg(root.at), {
                "duration": 8000
            });
        else if (!root.current.stopped)
            ToastService.info(I18n.tr("Added %1").arg(root.current.done.join(", ")));
    })
}
