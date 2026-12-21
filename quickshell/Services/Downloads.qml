pragma Singleton
pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import qs.Common
import qs.Services

Singleton {
    id: root

    property var list: []
    // Only changes when a download comes or goes, so that rows made from it live through the progress.
    property var names: []
    readonly property var working: list.filter(download => isWorking(download))
    readonly property real progress: {
        const total = list.reduce((sum, download) => sum + download.total, 0);
        return total > 0 ? list.reduce((sum, download) => sum + download.done, 0) / total : 0;
    }

    function find(name) {
        return list.find(download => download.name === name) ?? null;
    }

    function isWorking(download) {
        return ["download", "unpack", "setup"].includes(download?.stage);
    }

    function start(name) {
        Games.call("runners.install", {
            "name": name
        });
    }

    function pause(name) {
        Games.call("runners.pause", {
            "name": name
        });
    }

    function cancel(name) {
        Games.call("runners.cancel", {
            "name": name
        });
    }

    function size(bytes) {
        return bytes >= 1e9 ? I18n.tr("%1 GB").arg((bytes / 1e9).toFixed(1)) : I18n.tr("%1 MB").arg(Math.round(bytes / 1e6));
    }

    function timeLeft(download) {
        const minutes = Math.ceil((download.total - download.done) / download.speed / 60);
        return minutes < 60 ? I18n.tr("%1 min left").arg(minutes) : I18n.tr("%1 h %2 min left").arg(Math.floor(minutes / 60)).arg(minutes % 60);
    }

    function status(download) {
        const amount = I18n.tr("%1 of %2").arg(size(download.done)).arg(size(download.total));
        switch (download.stage) {
        case "download":
            return download.speed > 0 ? [amount, I18n.tr("%1 MB/s").arg((download.speed / 1e6).toFixed(1)), timeLeft(download)].join(" · ") : amount;
        case "paused":
            return I18n.tr("Paused") + " · " + amount;
        case "failed":
            return download.error;
        case "unpack":
            return I18n.tr("Unpacking…");
        case "cancel":
            return I18n.tr("Cancelling…");
        default:
            return I18n.tr("Getting the Steam runtime…");
        }
    }

    Component.onCompleted: Backend.subscribe("downloads", state => {
        const failed = state.downloads.find(download => download.stage === "failed" && root.isWorking(root.find(download.name)));
        const next = state.downloads.map(download => download.name);
        root.list = state.downloads;
        if (next.join("/") !== root.names.join("/"))
            root.names = next;
        if (failed)
            ToastService.show(I18n.tr("%1: %2").arg(failed.name).arg(failed.error), {
                "duration": 6000
            });
        else if (state.finished)
            ToastService.info(I18n.tr("%1 is installed").arg(state.finished));
    })
}
