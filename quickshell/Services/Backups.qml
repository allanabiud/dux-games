pragma Singleton
pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import qs.Common

// The backup being made, shown in a toast while it runs. Automatic ones also say how they ended; those started by
// hand are answered where they were started.
Singleton {
    id: root

    property var state: ({
            "running": false
        })
    readonly property bool running: state.running === true
    readonly property real progress: state.writing ? 1 : state.total > 0 ? state.done / state.total : 0

    signal ended(var state)

    function title(each) {
        if (each.auto)
            return I18n.tr("Automatic backup");
        switch (each.what) {
        case "gameSaves":
            return I18n.tr("Backing up all saves");
        case "saves":
            return I18n.tr("Backing up game saves");
        }
        return I18n.tr("Backing up everything");
    }

    function step(each) {
        if (each.writing)
            return I18n.tr("Writing the backup file");
        if (each.total > 0)
            return I18n.tr("Saves of %1 of %2 games").arg(each.done).arg(each.total);
        return I18n.tr("Finding saves");
    }

    function endText(each) {
        if (each.error)
            return I18n.tr("Automatic backup failed: %1").arg(each.error);
        return each.failed > 0 ? I18n.tr("Automatic backup made, the saves of %1 games left out").arg(each.failed) : I18n.tr("Automatic backup made");
    }

    Component.onCompleted: Backend.subscribe("backup", next => {
        const wasRunning = root.running;
        root.state = next;
        if (next.running) {
            ToastService.show(root.title(next) + " · " + root.step(next), {
                "duration": 600000
            });
            return;
        }
        if (!next.ended)
            return;
        if (next.auto)
            ToastService.show(root.endText(next), {
                "duration": next.error || next.failed > 0 ? 8000 : 4000
            });
        else if (wasRunning && ToastService.message.startsWith(root.title(next)))
            ToastService.dismiss();
        root.ended(next);
    })
}
