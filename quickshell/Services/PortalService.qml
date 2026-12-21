pragma Singleton
pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import qs.Services

Singleton {
    id: root

    // org.freedesktop.appearance color-scheme: 0 = no preference, 1 = prefer dark, 2 = prefer light
    property int systemColorScheme: 0
    property bool available: false
    readonly property bool systemPrefersLight: available && systemColorScheme !== 1

    Component.onCompleted: Backend.subscribe("colorScheme", state => {
        root.available = state.available === true;
        root.systemColorScheme = state.colorScheme || 0;
    })
}
