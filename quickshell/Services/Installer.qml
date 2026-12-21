pragma Singleton
pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import qs.Services

// The one installer that can run at a time. What it left behind waits here until it is added or discarded.
Singleton {
    id: root

    property var current: null
    readonly property bool done: current?.stage === "done"
    // Its window is open, or about to.
    readonly property bool showing: current?.stage === "run"

    signal finished

    Component.onCompleted: Backend.subscribe("install", state => {
        const wasDone = root.done;
        root.current = state.install ?? null;
        if (root.done && !wasDone)
            root.finished();
    })
}
