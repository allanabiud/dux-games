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
    // These follow Dux Shell, which has the same ones, until they are changed here.
    readonly property var shellKeys: ["radiusStrength", "density", "motionDuration", "reduceMotion", "springBounce", "enableRippleEffects", "dateFormat", "clockFormat"]
    property var shellValues: ({})
    readonly property int radiusStrength: follows("radiusStrength") ? shellValues.radiusStrength : adapter.radiusStrength
    readonly property string density: follows("density") ? shellValues.density : adapter.density
    readonly property string dateFormat: follows("dateFormat") ? shellValues.dateFormat : adapter.dateFormat
    readonly property string clockFormat: follows("clockFormat") ? shellValues.clockFormat : adapter.clockFormat
    readonly property int motionDuration: follows("motionDuration") ? shellValues.motionDuration : adapter.motionDuration
    readonly property bool reduceMotion: follows("reduceMotion") ? shellValues.reduceMotion : adapter.reduceMotion
    readonly property int springBounce: follows("springBounce") ? shellValues.springBounce : adapter.springBounce
    readonly property bool enableRippleEffects: follows("enableRippleEffects") ? shellValues.enableRippleEffects : adapter.enableRippleEffects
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
    property alias runnersInstalledOnly: adapter.runnersInstalledOnly
    property alias backUpSaves: adapter.backUpSaves
    property alias savesKept: adapter.savesKept
    property alias autoBackup: adapter.autoBackup
    property alias autoBackupParts: adapter.autoBackupParts
    property alias backupFrequency: adapter.backupFrequency
    property alias backupsKept: adapter.backupsKept
    property alias backupFolder: adapter.backupFolder
    property alias gamepad: adapter.gamepad
    property alias windowWidth: adapter.windowWidth
    property alias windowHeight: adapter.windowHeight
    property alias windowMaximized: adapter.windowMaximized
    property alias runnerUpdates: adapter.runnerUpdates

    function hasSetting(key) {
        return key in Defaults.DEFAULTS;
    }

    function follows(key) {
        return key in shellValues && !adapter.setHere.includes(key);
    }

    // set is how the settings rows change a value, so that one that follows Dux Shell stops following it.
    function set(key, value) {
        if (!shellKeys.includes(key)) {
            root[key] = value;
            return;
        }
        adapter[key] = value;
        if (!adapter.setHere.includes(key))
            adapter.setHere = [...adapter.setHere, key];
    }

    // The default of a setting that Dux Shell has is its value there.
    function isDefault(keys) {
        return keys.every(key => shellKeys.includes(key) ? !adapter.setHere.includes(key) && (shellFound || adapter[key] === Defaults.DEFAULTS[key]) : root[key] === Defaults.DEFAULTS[key]);
    }

    function resetToDefault(keys) {
        for (const key of keys) {
            if (shellKeys.includes(key)) {
                adapter[key] = Defaults.DEFAULTS[key];
                adapter.setHere = adapter.setHere.filter(other => other !== key);
            } else {
                root[key] = Defaults.DEFAULTS[key];
            }
        }
    }

    // shellValuesOf keeps only values this app understands.
    function shellValuesOf(settings) {
        const fits = {
            "radiusStrength": value => Number.isInteger(value) && value >= 0 && value <= 100,
            "density": value => ["spacious", "comfortable", "compact", "dense"].includes(value),
            "dateFormat": value => ["locale", "relative", "dmy", "mdy", "iso", "isoSeconds", "dMonY", "monDY"].includes(value),
            "clockFormat": value => ["auto", "24h", "12h", "24hSeconds", "12hSeconds"].includes(value),
            "motionDuration": value => Number.isInteger(value) && value >= -1 && value <= 4,
            "reduceMotion": value => typeof value === "boolean",
            "springBounce": value => Number.isInteger(value) && value >= 0 && value <= 2,
            "enableRippleEffects": value => typeof value === "boolean"
        };
        const values = {};
        for (const key of shellKeys) {
            if (fits[key](settings[key]))
                values[key] = settings[key];
        }
        return values;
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
                const settings = JSON.parse(text());
                root.shellTitleBars = settings.floatingWindowTitleBars !== false;
                root.shellValues = root.shellValuesOf(settings);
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
            root.shellValues = {};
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
            property string dateFormat: "locale"
            property string clockFormat: "auto"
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
            property real focusRingWidth: 2
            property string focusRingColor: "tertiary"
            property string titleBar: "auto"
            // The settings that Dux Shell also has and that were changed here, which stop following it.
            property list<string> setHere: []
            property real floatingWindowTransparency: 1.0
            property bool floatingWindowForegroundLayers: true
            property real floatingWindowForegroundTransparency: 1.0
            property list<string> gamesFolders: []
            // The only folder v0.1.0 knew, moved to gamesFolders.
            property string gamesFolder: ""
            property string installDir: ""
            property string prefixesDir: ""
            property string runnersDir: ""
            property int coverWidth: 180
            property string sortBy: "name"
            property string viewMode: "cover"
            property bool startFullscreen: false
            property string trayIcon: "playing"
            property string onLaunch: "stay"
            property bool reopenAfterGame: true
            property bool saveLogs: false
            property bool runnersInstalledOnly: false
            property bool backUpSaves: true
            property int savesKept: 5
            property bool autoBackup: false
            property string autoBackupParts: "everything"
            property string backupFrequency: "weekly"
            property int backupsKept: 5
            property string backupFolder: ""
            property bool gamepad: true
            property int windowWidth: 1080
            property int windowHeight: 720
            property bool windowMaximized: true
            property bool runnerUpdates: true
        }
    }
}
