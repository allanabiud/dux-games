package backend

import (
	"testing"

	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRecentlyPlayedIsNewestFirstWithoutHiddenOrUnplayed(t *testing.T) {
	recent := recentlyPlayed([]library.Game{
		{ID: "old", LastPlayed: 1}, {ID: "never"}, {ID: "new", LastPlayed: 3}, {ID: "hidden", LastPlayed: 4, Hidden: true},
	})
	require.Len(t, recent, 2)
	assert.Equal(t, []string{"new", "old"}, []string{recent[0].ID, recent[1].ID})
}
