package awake

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestUpdateHoldsOnceUntilNoLongerWanted(t *testing.T) {
	held, released := 0, 0
	k := &Keeper{hold: func() (func(), error) {
		held++
		return func() { released++ }, nil
	}}
	yes, no := func() bool { return true }, func() bool { return false }

	k.Update(no)
	assert.Equal(t, []int{0, 0}, []int{held, released})
	k.Update(yes)
	k.Update(yes)
	assert.Equal(t, []int{1, 0}, []int{held, released})
	k.Update(no)
	k.Update(no)
	assert.Equal(t, []int{1, 1}, []int{held, released})
	k.Update(yes)
	assert.Equal(t, []int{2, 1}, []int{held, released})
}

func TestUpdateTriesAgainAfterFailure(t *testing.T) {
	fail, released := true, false
	k := &Keeper{hold: func() (func(), error) {
		if fail {
			return nil, errors.New("no bus")
		}
		return func() { released = true }, nil
	}}

	k.Update(func() bool { return true })
	k.Update(func() bool { return false })
	assert.False(t, released)
	fail = false
	k.Update(func() bool { return true })
	k.Update(func() bool { return false })
	assert.True(t, released)
}

func TestTouchHoldsUntilQuietAndKeepsAGameHeld(t *testing.T) {
	var mu sync.Mutex
	held, released := 0, 0
	counts := func() []int {
		mu.Lock()
		defer mu.Unlock()
		return []int{held, released}
	}
	k := &Keeper{quiet: 100 * time.Millisecond, hold: func() (func(), error) {
		mu.Lock()
		defer mu.Unlock()
		held++
		return func() {
			mu.Lock()
			defer mu.Unlock()
			released++
		}, nil
	}}

	k.Touch()
	assert.Eventually(t, func() bool { return counts()[0] == 1 }, time.Second, 5*time.Millisecond)
	for range 5 {
		time.Sleep(40 * time.Millisecond)
		k.Touch()
	}
	assert.Equal(t, []int{1, 0}, counts(), "presses keep it held")
	assert.Eventually(t, func() bool { return counts()[1] == 1 }, time.Second, 5*time.Millisecond)

	k.Update(func() bool { return true })
	k.Touch()
	time.Sleep(250 * time.Millisecond)
	assert.Equal(t, []int{2, 1}, counts(), "a running game keeps it held after the presses end")
	k.Update(func() bool { return false })
	assert.Equal(t, []int{2, 2}, counts())
}
