package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// AmbushState 本地客户端持久化状态（市场阶段、资金、埋伏池、复盘记录、SOP勾选）
type AmbushState struct {
	Regime    string            `json:"regime"`
	Capital   float64           `json:"capital"`
	Watchlist []json.RawMessage `json:"watchlist"`
	Journal   []json.RawMessage `json:"journal"`
	SOP       map[string]bool   `json:"sop"`
	UpdatedAt string            `json:"updated_at"`
}

// AmbushStateStore 管理本地磁盘上的埋伏工作台状态文件
type AmbushStateStore struct {
	mu       sync.RWMutex
	filePath string
}

// DefaultAmbushDataDir 返回默认本地客户端数据目录
func DefaultAmbushDataDir() string {
	if envDir := os.Getenv("INVESTOOL_DATA_DIR"); envDir != "" {
		return envDir
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return filepath.Join(".", ".investool")
	}
	return filepath.Join(home, ".investool")
}

// NewAmbushStateStore 创建状态存储实例
func NewAmbushStateStore(dataDir string) *AmbushStateStore {
	if dataDir == "" {
		dataDir = DefaultAmbushDataDir()
	}
	return &AmbushStateStore{
		filePath: filepath.Join(dataDir, "ambush_state.json"),
	}
}

// FilePath 返回持久化文件路径
func (s *AmbushStateStore) FilePath() string {
	return s.filePath
}

// Load 读取本地持久化状态；文件不存在时 exists 返回 false
func (s *AmbushStateStore) Load() (*AmbushState, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	raw, err := os.ReadFile(s.filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	var st AmbushState
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil, true, err
	}
	return &st, true, nil
}

// Save 以临时文件 + 原子重命名方式保存状态到磁盘
func (s *AmbushStateStore) Save(st *AmbushState) error {
	if st == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(s.filePath), 0o755); err != nil {
		return err
	}
	copyState := *st
	copyState.UpdatedAt = time.Now().Format(time.RFC3339)

	data, err := json.MarshalIndent(copyState, "", "  ")
	if err != nil {
		return err
	}

	tmpPath := s.filePath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmpPath, s.filePath)
}
