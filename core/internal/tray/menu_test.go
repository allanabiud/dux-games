package tray

import (
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMenuShowsEntriesAndRunsOnlyTheCurrentOnes(t *testing.T) {
	ran := make(chan string, 1)
	tray := &Tray{revision: 7, state: State{Menu: []Entry{
		{Label: "Stop my_game", Run: func() { ran <- "stop" }},
		{},
		{Label: "Quit"},
	}}}
	menu := menuMethods{tray}

	revision, root, failure := menu.GetLayout(rootID, -1, nil)
	require.Nil(t, failure)
	assert.EqualValues(t, 7, revision)
	require.Len(t, root.Children, 3)
	first := root.Children[0].Value().(menuItem)
	assert.Equal(t, "Stop my__game", first.Props["label"].Value())
	assert.Equal(t, "separator", root.Children[1].Value().(menuItem).Props["type"].Value())

	require.Nil(t, menu.Event(first.ID, "clicked", dbus.MakeVariant(""), 0))
	select {
	case got := <-ran:
		assert.Equal(t, "stop", got)
	case <-time.After(time.Second):
		t.Fatal("the entry did not run")
	}

	tray.revision++
	require.Nil(t, menu.Event(first.ID, "clicked", dbus.MakeVariant(""), 0))
	select {
	case <-ran:
		t.Fatal("a click on an outdated menu must do nothing")
	case <-time.After(50 * time.Millisecond):
	}
}
