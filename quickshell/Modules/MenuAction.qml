import QtQuick
import qs.DCommon.Widgets

// A menu row that never takes the focus itself. One that did would keep it the next time the menu opens, and Enter
// would run that row again instead of the marked one.
DMenuItem {
    focusPolicy: Qt.NoFocus
}
