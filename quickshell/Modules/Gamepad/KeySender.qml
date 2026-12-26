import QtQuick
import QtTest
import qs.Services

// Presses keys inside our own window. Qt offers this only in its test module, so it is loaded when a gamepad is.
Item {
    function press(key) {
        Gamepad.sending = true;
        events.keyClick(key, Qt.NoModifier, -1);
        Gamepad.sending = false;
    }

    // One character of ASCII.
    function type(character) {
        Gamepad.sending = true;
        events.keyClickChar(character, Qt.NoModifier, -1);
        Gamepad.sending = false;
    }

    TestEvent {
        id: events
    }
}
