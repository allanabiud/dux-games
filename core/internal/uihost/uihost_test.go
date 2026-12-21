package uihost

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestChildEnvironDropsWhatWasForTheHost(t *testing.T) {
	env := []string{"HOME=/h", "DGAMES_START_HIDDEN=1", "DGAMES_SELECTED=old"}
	assert.Equal(t, []string{"HOME=/h", "DGAMES_UI_CHILD=1", "DGAMES_SELECTED=new"}, childEnviron(env, "new"))
	assert.Equal(t, "DGAMES_START_HIDDEN=1", env[1])
}
