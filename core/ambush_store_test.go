package core

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAmbushStateStore_SaveAndLoad(t *testing.T) {
	dir := t.TempDir()
	store := NewAmbushStateStore(dir)
	assert.Equal(t, filepath.Join(dir, "ambush_state.json"), store.FilePath())

	// 初始文件不存在
	st, exists, err := store.Load()
	require.NoError(t, err)
	assert.False(t, exists)
	assert.Nil(t, st)

	// 写入状态
	input := &AmbushState{
		Regime:  "rotation",
		Capital: 600000,
		Watchlist: []json.RawMessage{
			json.RawMessage(`{"id":"cn_601117","code":"601117.SH","name":"中国化学"}`),
		},
		Journal: []json.RawMessage{},
		SOP:     map[string]bool{"sop_1": true, "sop_2": true},
	}
	require.NoError(t, store.Save(input))

	// 读取校验
	loaded, exists, err := store.Load()
	require.NoError(t, err)
	assert.True(t, exists)
	require.NotNil(t, loaded)
	assert.Equal(t, "rotation", loaded.Regime)
	assert.Equal(t, 600000.0, loaded.Capital)
	assert.Len(t, loaded.Watchlist, 1)
	assert.True(t, loaded.SOP["sop_1"])
	assert.NotEmpty(t, loaded.UpdatedAt)
}
