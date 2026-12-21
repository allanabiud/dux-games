pragma Singleton
pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Io
import QtCore
import qs.DCommon.Common as DC
import qs.Services

Singleton {
    id: root

    readonly property url home: StandardPaths.standardLocations(StandardPaths.HomeLocation)[0]
    readonly property url xdgCache: StandardPaths.standardLocations(StandardPaths.GenericCacheLocation)[0]
    readonly property url cache: `${xdgCache}/dgames`
    readonly property url imagecache: `${cache}/imagecache`
    readonly property url stateDir: `${StandardPaths.writableLocation(StandardPaths.GenericStateLocation)}/dgames`
    readonly property string configHome: Quickshell.env("XDG_CONFIG_HOME") || Quickshell.env("HOME") + "/.config"
    readonly property string configDir: configHome + "/dgames"
    readonly property string dataDir: (Quickshell.env("XDG_DATA_HOME") || Quickshell.env("HOME") + "/.local/share") + "/dgames"
    readonly property string shellSettings: configHome + "/dms/settings.json"
    readonly property string legacyShellSettings: configHome + "/DankMaterialShell/settings.json"
    property bool ready: false

    function stringify(path: url): string {
        return path.toString().replace(/%20/g, " ");
    }

    function strip(path: url): string {
        return stringify(path).replace("file://", "");
    }

    function shortenHome(path: string): string {
        const home = strip(root.home);
        if (path === home)
            return "~";
        if (path.startsWith(home + "/"))
            return "~" + path.slice(home.length);
        return path;
    }

    readonly property int iconThemeRevision: Quickshell.iconThemeRevision
    // Emptied in place: reassigning it in the resolver would loop every binding that resolves an icon.
    readonly property var _iconMemo: ({
            "revision": 0,
            "paths": {}
        })

    function resolveIconPath(iconName: string): string {
        if (!iconName)
            return "";
        const revision = iconThemeRevision;
        if (_iconMemo.revision !== revision) {
            _iconMemo.revision = revision;
            _iconMemo.paths = {};
        }
        const cached = _iconMemo.paths[iconName];
        if (cached !== undefined)
            return cached;
        const resolved = literalIconSource(iconName) || themeIconUrl(iconName);
        if (resolved !== "")
            _iconMemo.paths[iconName] = resolved;
        return resolved;
    }

    // The inline half serves a DCommon that predates themeIconUrl.
    function themeIconUrl(iconName: string): string {
        if (typeof DC.Paths.themeIconUrl === "function")
            return DC.Paths.themeIconUrl(iconName);
        const url = Quickshell.iconPath(iconName, true);
        return url ? url + "?rev=" + iconThemeRevision : url;
    }

    function literalIconSource(source: string): string {
        switch (true) {
        case source.startsWith("/"):
            return "file://" + source;
        case /^https?:\/\//.test(source):
            return source;
        default:
            return "";
        }
    }

    function fileUrl(path: string): string {
        return path ? "file://" + path.split("/").map(encodeURIComponent).join("/") : "";
    }

    function copyPathToClipboard(path: string): void {
        Quickshell.clipboardText = path;
    }

    Process {
        command: ["mkdir", "-p", root.strip(root.imagecache), root.configDir, root.strip(root.stateDir)]
        running: true
        onExited: code => {
            if (code !== 0)
                Log.warn(`mkdir of the app dirs exited with ${code}`);
            root.ready = true;
        }
    }
}
