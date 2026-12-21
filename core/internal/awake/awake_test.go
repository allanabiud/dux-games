package awake

import (
	"errors"
	"testing"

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
