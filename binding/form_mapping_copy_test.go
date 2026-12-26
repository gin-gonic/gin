package binding

import (
	"mime/multipart"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMapFormMapTargets(t *testing.T) {
	source := map[string][]string{"name": {"gin"}}

	t.Run("pointer to map", func(t *testing.T) {
		target := map[string]string{}
		require.NoError(t, mapForm(&target, source))
		assert.Equal(t, "gin", target["name"])
	})

	t.Run("map by value", func(t *testing.T) {
		target := map[string]string{}
		require.NoError(t, mapForm(target, source))
		assert.Equal(t, "gin", target["name"])
	})
}

func TestMapFormStructTypedFields(t *testing.T) {
	var target struct {
		At    time.Time            `form:"at"`
		AtPtr *time.Time           `form:"at_ptr"`
		File  multipart.FileHeader `form:"file"`
	}
	source := map[string][]string{
		"at":     {"2026-12-26T10:00:00Z"},
		"at_ptr": {"2026-12-26T10:00:00Z"},
		"file":   {"ignored"},
	}

	require.NoError(t, mapForm(&target, source))

	want := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	assert.True(t, want.Equal(target.At))
	require.NotNil(t, target.AtPtr)
	assert.True(t, want.Equal(*target.AtPtr))
	assert.Empty(t, target.File.Filename)
}
