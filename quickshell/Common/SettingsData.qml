pragma Singleton
pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Io
import qs.Common
import qs.DCommon.Common as DC
import "SettingsDefaults.js" as Defaults

Singleton {
    id: root

    property bool popoutElevationEnabled: true
    property bool scrollbarsEnabled: true
    property int textRenderType: DC.Style.TextRenderType.Qt
    property int textRenderQuality: DC.Style.TextRenderQuality.Default
    property bool blurBorderEnabled: true
    property real blurBorderOpacity: 0.35
    property real blurLayerOutlineOpacity: 0
    property string blurBorderColor: "outline"
    property string blurBorderCustomColor: "#ffffff"

    property alias themeMode: adapter.themeMode
    property alias colorSource: adapter.colorSource
    property alias presetTheme: adapter.presetTheme
    property alias customThemeFile: adapter.customThemeFile
    property alias radiusStrength: adapter.radiusStrength
    property alias density: adapter.density
    property alias motionDuration: adapter.motionDuration
    property alias reduceMotion: adapter.reduceMotion
    property alias springBounce: adapter.springBounce
    property alias enableRippleEffects: adapter.enableRippleEffects
    property alias fontSource: adapter.fontSource
    property alias fontFamily: adapter.fontFamily
    property alias monoFontFamily: adapter.monoFontFamily
    property alias displayFontFamily: adapter.displayFontFamily
    property alias fontWeight: adapter.fontWeight
    property alias fontScale: adapter.fontScale
    property alias focusRingEnabled: adapter.focusRingEnabled
    property alias focusRingWidth: adapter.focusRingWidth
    property alias focusRingColor: adapter.focusRingColor
    property alias titleBar: adapter.titleBar
    property bool shellTitleBars: true
    property bool shellFound: false
    readonly property bool windowTitleBars: titleBar === "auto" ? shellTitleBars : titleBar === "show"
    property alias floatingWindowTransparency: adapter.floatingWindowTransparency
    property alias floatingWindowForegroundLayers: adapter.floatingWindowForegroundLayers
    property alias floatingWindowForegroundTransparency: adapter.floatingWindowForegroundTransparency
    property alias gamesFolders: adapter.gamesFolders
    // Where new things go. Empty is the usual place.
    property alias installDir: adapter.installDir
    property alias prefixesDir: adapter.prefixesDir
    property alias runnersDir: adapter.runnersDir
    readonly property string usualInstallDir: gamesFolders[0] ?? Paths.strip(Paths.home) + "/Games"
    property alias coverWidth: adapter.coverWidth
    property alias sortBy: adapter.sortBy
    property alias viewMode: adapter.viewMode
    property alias startFullscreen: adapter.startFullscreen
    property alias trayIcon: adapter.trayIcon
    property alias onLaunch: adapter.onLaunch
    property alias reopenAfterGame: adapter.reopenAfterGame
    property alias saveLogs: adapter.saveLogs
    property alias gamepad: adapter.gamepad
    property alias windowWidth: adapter.windowWidth
    property alias windowHeight: adapter.windowHeight

    function hasSetting(key) {
        return key in Defaults.DEFAULTS;
    }

    function isDefault(keys) {
        return keys.every(key => root[key] === Defaults.DEFAULTS[key]);
    }

    function resetToDefault(keys) {
        for (const key of keys)
            root[key] = Defaults.DEFAULTS[key];
    }

    function addGamesFolder(path) {
        if (!gamesFolders.includes(path))
            gamesFolders = [...gamesFolders, path];
    }

    function removeGamesFolder(path) {
        gamesFolders = gamesFolders.filter(folder => folder !== path);
    }

    function save() {
        store.flush();
    }

    Component.onCompleted: store.read()
    Component.onDestruction: store.flush()

    FileView {
        id: shellSettings

        property bool legacy: false

        path: legacy ? Paths.legacyShellSettings : Paths.shellSettings
        blockLoading: true
        watchChanges: true
        printErrors: false

        onLoaded: {
            try {
                root.shellTitleBars = JSON.parse(text()).floatingWindowTitleBars !== false;
                root.shellFound = true;
            } catch (e) {
                // Half-written file: the next change brings the whole one.
            }
        }
        onLoadFailed: {
            if (!legacy) {
                legacy = true;
                return;
            }
            root.shellTitleBars = true;
            root.shellFound = false;
        }
        onFileChanged: reload()
    }

    JsonStore {
        id: store

        name: "settings"
        path: Paths.configDir + "/ui-settings.json"
        watchChanges: true

        onLoadedChanged: {
            if (adapter.gamesFolder === "")
                return;
            root.addGamesFolder(adapter.gamesFolder);
            adapter.gamesFolder = "";
        }

        adapter: JsonAdapter {
            id: adapter
            property string themeMode: "auto"
            property string colorSource: "auto"
            property string presetTheme: "purple"
            property string customThemeFile: ""
            property int radiusStrength: 50
            property string density: "comfortable"
            property int motionDuration: 2
            property bool reduceMotion: false
            property int springBounce: 1
            property bool enableRippleEffects: true
            property string fontSource: "auto"
            property string fontFamily: ""
            property string monoFontFamily: ""
            property string displayFontFamily: ""
            property int fontWeight: 400
            property real fontScale: 1.0
            property bool focusRingEnabled: true
            property real focusRingWidth: 1.5
            property string focusRingColor: "primary"
            property string titleBar: "auto"
            property real floatingWindowTransparency: 1.0
            property bool floatingWindowForegroundLayers: true
            property real floatingWindowForegroundTransparency: 1.0
            property list<string> gamesFolders: []
            // The only folder v0.1.0 knew, moved to gamesFolders.
            property string gamesFolder: ""
            property string installDir: ""
            property string prefixesDir: ""
            property string runnersDir: ""
            property int coverWidth: 176
            property string sortBy: "name"
            property string viewMode: "cover"
            property bool startFullscreen: false
            property string trayIcon: "playing"
            property string onLaunch: "stay"
            property bool reopenAfterGame: true
            property bool saveLogs: false
            property bool gamepad: true
            property int windowWidth: 1080
            property int windowHeight: 720
        }
    }
}
