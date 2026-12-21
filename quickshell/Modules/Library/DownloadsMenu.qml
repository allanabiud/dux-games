import QtQuick
import QtQuick.Controls
import qs.Common
import qs.DCommon.Common as DC
import qs.DCommon.Widgets
import qs.Services
import qs.Widgets

// Looks like the menus next to it, but its rows have buttons of their own to move through.
Popup {
    id: root

    function openAt(pointX, pointY) {
        x = pointX;
        y = pointY;
        open();
    }

    width: Math.min(400, (parent?.Window.width ?? 0) - DC.Style.menuScreenMargin * 2)
    padding: Theme.spacingXS
    margins: 0
    modal: true
    dim: true
    focus: true
    closePolicy: Popup.CloseOnEscape | Popup.CloseOnPressOutside
    onOpened: contentItem.forceActiveFocus()

    Overlay.modal: Item {}

    Connections {
        target: Downloads

        function onNamesChanged() {
            if (Downloads.names.length === 0)
                root.close();
        }
    }

    background: DC.ElevationShadow {
        level: Theme.elevationLevel2
        fallbackOffset: Theme.spacingXS
        targetColor: Theme.cardSurface
        targetRadius: Theme.cornerRadiusL
        borderColor: Theme.outlineMedium
        borderWidth: Theme.layerOutlineWidth
        shadowEnabled: Theme.elevationEnabled && DC.Style.popoutElevationEnabled
    }

    contentItem: FocusScope {
        implicitHeight: list.height

        DFlickable {
            id: list

            width: parent.width
            height: Math.min(rows.height, 360)
            contentHeight: rows.height
            clip: true

            Column {
                id: rows

                width: parent.width

                Repeater {
                    model: Downloads.names

                    DownloadRow {
                        required property string modelData

                        name: modelData
                        paintBackground: false
                    }
                }
            }
        }
    }

    enter: Transition {
        enabled: Theme.animationsEnabled

        DC.DAnim {
            property: "opacity"
            from: 0
            to: 1
            duration: Theme.expressiveDurations.expressiveEffects
            easing.bezierCurve: Theme.expressiveCurves.expressiveEffects
        }
    }

    exit: Transition {
        enabled: Theme.animationsEnabled

        DC.DAnim {
            property: "opacity"
            from: 1
            to: 0
            duration: Theme.expressiveDurations.expressiveFastEffects
            easing.bezierCurve: Theme.expressiveCurves.expressiveFastEffects
        }
    }
}
