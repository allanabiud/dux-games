import QtQuick
import qs.Common
import qs.DCommon.Settings

// A part of a dialog under a heading, which can have buttons of its own.
Column {
    id: root

    property alias title: label.text
    property alias headerActions: label.actions

    width: parent?.width ?? 0
    spacing: Theme.spacingM

    SettingsSectionLabel {
        id: label
        // The focus ring of a button reaches over what is below.
        z: 1
        topGap: 0
        bottomGap: 0
    }
}
