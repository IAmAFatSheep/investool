package core

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/axiaoxin-com/investool/datacenter/eastmoney"
	"github.com/axiaoxin-com/investool/models"
	"github.com/axiaoxin-com/logging"
)

// DailyStrategyItem 每日低位埋伏策略中的具体标的（含完整股票编号、名称与当日操作计划）
type DailyStrategyItem struct {
	Code            string  `json:"code"`
	PureCode        string  `json:"pure_code"`
	Name            string  `json:"name"`
	Industry        string  `json:"industry"`
	PoolType        string  `json:"pool_type"`
	Grade           string  `json:"grade"`
	TotalScore      float64 `json:"total_score"`
	Price           float64 `json:"price"`
	PricePercentile float64 `json:"price_percentile"`
	PE              float64 `json:"pe"`
	PB              float64 `json:"pb"`
	Gxl             float64 `json:"gxl"`
	SuggestedAction string  `json:"suggested_action"`
	PlanPosition    float64 `json:"plan_position"`
	BuyZone         string  `json:"buy_zone"`
	StopLoss        float64 `json:"stop_loss"`
	Breakout        float64 `json:"breakout"`
	Target1             float64 `json:"target_1"`
	RiskRewardRatio     float64 `json:"risk_reward_ratio"`
	VolumeRatio         float64 `json:"volume_ratio"`
	PeakVolumeRatio     float64 `json:"peak_volume_ratio"`
	VolumeSignal        string  `json:"volume_signal"`
	BottomVolumeMatched bool    `json:"bottom_volume_matched"`
	Catalyst            string  `json:"catalyst"`
	CatalystDate        string  `json:"catalyst_date"`
	Thesis              string  `json:"thesis"`
	LiveUpdated         bool    `json:"live_updated"`
}

// DailyStrategySnapshot 某一日的完整低位埋伏策略快照
type DailyStrategySnapshot struct {
	StrategyDate        string              `json:"strategy_date"`
	UpdatedAt           string              `json:"updated_at"`
	Source              string              `json:"source"`
	TriggerReason       string              `json:"trigger_reason"`
	MarketRegime        string              `json:"market_regime"`
	RegimeLabel         string              `json:"regime_label"`
	RecommendedTotalPos float64             `json:"recommended_total_pos"`
	Summary             string              `json:"summary"`
	LiveSuccessCount    int                 `json:"live_success_count"`
	TotalCount          int                 `json:"total_count"`
	ErrorNote           string              `json:"error_note"`
	Items               []DailyStrategyItem `json:"items"`
}

// DailyScheduleConfig 每日自动更新策略的定时调度配置
type DailyScheduleConfig struct {
	AutoUpdateEnabled      bool     `json:"auto_update_enabled"`
	UpdateTimes            []string `json:"update_times"`
	UpdateOnStartupIfStale bool     `json:"update_on_startup_if_stale"`
	TrackedCodes           []string `json:"tracked_codes"`
	IncludeMarketScan      bool     `json:"include_market_scan"`
}

// DefaultDailyScheduleConfig 返回默认每日定时更新配置（交易日 09:15 盘前 + 15:10 盘后）
func DefaultDailyScheduleConfig() DailyScheduleConfig {
	return DailyScheduleConfig{
		AutoUpdateEnabled:      true,
		UpdateTimes:            []string{"09:15", "15:10"},
		UpdateOnStartupIfStale: true,
		TrackedCodes: []string{
			"601117.SH",
			"600309.SH",
			"600031.SH",
			"600406.SH",
			"300760.SZ",
			"600036.SH",
			"600690.SH",
			"300750.SZ",
			"000400.SZ",
			"600941.SH",
		},
		IncludeMarketScan: false,
	}
}

// Normalize 规范化调度配置
func (c *DailyScheduleConfig) Normalize() {
	validTimes := make([]string, 0, len(c.UpdateTimes))
	seenTime := map[string]bool{}
	for _, raw := range c.UpdateTimes {
		t := strings.TrimSpace(raw)
		if len(t) != 5 || t[2] != ':' {
			continue
		}
		if _, err := time.Parse("15:04", t); err != nil {
			continue
		}
		if !seenTime[t] {
			seenTime[t] = true
			validTimes = append(validTimes, t)
		}
	}
	if len(validTimes) == 0 {
		validTimes = []string{"09:15", "15:10"}
	}
	sort.Strings(validTimes)
	c.UpdateTimes = validTimes

	cleanCodes := make([]string, 0, len(c.TrackedCodes))
	seenCode := map[string]bool{}
	for _, raw := range c.TrackedCodes {
		code := strings.ToUpper(strings.TrimSpace(raw))
		if code == "" {
			continue
		}
		if !seenCode[code] {
			seenCode[code] = true
			cleanCodes = append(cleanCodes, code)
		}
	}
	if len(cleanCodes) == 0 {
		cleanCodes = DefaultDailyScheduleConfig().TrackedCodes
	}
	c.TrackedCodes = cleanCodes
}

// CuratedAmbushBaseline 返回内置 10 只真实 A 股低位埋伏基准标的（含具体名称与编号，覆盖 A池/B池/C池底部放量/防御池）
func CuratedAmbushBaseline(now time.Time) []DailyStrategyItem {
	addDays := func(d int) string {
		return now.AddDate(0, 0, d).Format("2006-01-02")
	}
	return []DailyStrategyItem{
		{
			Code:                "601117.SH",
			PureCode:            "601117",
			Name:                "中国化学",
			Industry:            "化学工程",
			PoolType:            "A池·景气反转",
			Grade:               "S级",
			TotalScore:          86.5,
			Price:               6.90,
			PricePercentile:     18.0,
			PE:                  6.45,
			PB:                  0.59,
			Gxl:                 4.58,
			SuggestedAction:     "底仓30%介入",
			PlanPosition:        15,
			BuyZone:             "6.60~7.00",
			StopLoss:            6.35,
			Breakout:            7.35,
			Target1:             8.30,
			RiskRewardRatio:     2.55,
			VolumeRatio:         1.32,
			PeakVolumeRatio:     1.65,
			VolumeSignal:        "底部温和增量 1.32x",
			BottomVolumeMatched: false,
			Catalyst:            "12月全年新签合同公告 + 央企高分红与年报业绩验证",
			CatalystDate:        addDays(18),
			Thesis:              "PE 6.5x / PB 0.59x 深度破净、股息率 4.58%；Q3 单季扣非 +12.92% 拐点初现，前三季经营现金流转正 +8.78 亿。",
		},
		{
			Code:                "600309.SH",
			PureCode:            "600309",
			Name:                "万华化学",
			Industry:            "基础化工",
			PoolType:            "C池·底部放量",
			Grade:               "S级",
			TotalScore:          84.0,
			Price:               71.80,
			PricePercentile:     21.0,
			PE:                  14.20,
			PB:                  2.45,
			Gxl:                 2.95,
			SuggestedAction:     "底部放量介入(底仓30%)",
			PlanPosition:        15,
			BuyZone:             "69.00~72.50",
			StopLoss:            65.80,
			Breakout:            75.60,
			Target1:             88.00,
			RiskRewardRatio:     2.70,
			VolumeRatio:         1.92,
			PeakVolumeRatio:     2.48,
			VolumeSignal:        "底部放量启动 1.92x（3阳1阴）",
			BottomVolumeMatched: true,
			Catalyst:            "MDI 价格周期筑底回暖 + 乙烯二期及新材料项目投产放量",
			CatalystDate:        addDays(22),
			Thesis:              "化工周期底部区间横盘收敛，近5日均量较前期地量放大约1.92倍且放量偏阳，呈典型底部放量资金吸筹启动特征。",
		},
		{
			Code:                "600031.SH",
			PureCode:            "600031",
			Name:                "三一重工",
			Industry:            "工程机械",
			PoolType:            "C池·底部放量",
			Grade:               "A级",
			TotalScore:          81.5,
			Price:               17.45,
			PricePercentile:     24.5,
			PE:                  21.80,
			PB:                  2.12,
			Gxl:                 2.10,
			SuggestedAction:     "底部放量介入(底仓30%)",
			PlanPosition:        12,
			BuyZone:             "16.70~17.60",
			StopLoss:            15.90,
			Breakout:            18.40,
			Target1:             21.50,
			RiskRewardRatio:     2.61,
			VolumeRatio:         1.76,
			PeakVolumeRatio:     2.25,
			VolumeSignal:        "底部放量启动 1.76x（3阳0阴）",
			BottomVolumeMatched: true,
			Catalyst:            "挖掘机内销企稳回升 + 海外市场高毛利订单交付催化",
			CatalystDate:        addDays(26),
			Thesis:              "股价处于长周期低位箱体且均线粘合走平，近期持续温和放量收阳（量比1.76x），具备底部放量突破与出海业绩弹性。",
		},
		{
			Code:            "600406.SH",
			PureCode:        "600406",
			Name:            "国电南瑞",
			Industry:        "电网设备",
			PoolType:        "A池·景气反转",
			Grade:           "A级",
			TotalScore:      81.0,
			Price:           22.73,
			PricePercentile: 24.0,
			PE:              21.70,
			PB:              3.59,
			Gxl:             2.76,
			SuggestedAction: "底仓30%介入",
			PlanPosition:    15,
			BuyZone:         "21.80~22.80",
			StopLoss:        20.90,
			Breakout:        24.10,
			Target1:         27.20,
			RiskRewardRatio: 2.44,
			Catalyst:        "岁末年初国网年度招标 + 项目集中验收结算回款确认",
			CatalystDate:    addDays(25),
			Thesis:          "国网投资稳健增长、“十五五”电网投入明确；估值较参考值折价 21.4%，重点跟踪 Q4 现金回款改善。",
		},
		{
			Code:            "300760.SZ",
			PureCode:        "300760",
			Name:            "迈瑞医疗",
			Industry:        "医疗器械",
			PoolType:        "B池·事件/高低切",
			Grade:           "A级",
			TotalScore:      79.5,
			Price:           167.30,
			PricePercentile: 16.0,
			PE:              25.80,
			PB:              5.21,
			Gxl:             2.53,
			SuggestedAction: "底仓30%介入",
			PlanPosition:    12,
			BuyZone:         "160.00~168.00",
			StopLoss:        154.00,
			Breakout:        176.50,
			Target1:         202.00,
			RiskRewardRatio: 2.61,
			Catalyst:        "年末医院设备更新招采落地 + 年度业绩预告窗口",
			CatalystDate:    addDays(32),
			Thesis:          "长周期深度回撤后较参考值折价 28.1%；经营现金流 48.77 亿 (+24.35%) 高于归母净利，高现金流支撑高低切修复。",
		},
		{
			Code:            "600036.SH",
			PureCode:        "600036",
			Name:            "招商银行",
			Industry:        "银行",
			PoolType:        "防御池·高息低波",
			Grade:           "A级",
			TotalScore:      80.0,
			Price:           42.45,
			PricePercentile: 28.0,
			PE:              7.10,
			PB:              0.93,
			Gxl:             4.75,
			SuggestedAction: "确认70%持有",
			PlanPosition:    15,
			BuyZone:         "40.80~42.50",
			StopLoss:        39.20,
			Breakout:        44.20,
			Target1:         48.80,
			RiskRewardRatio: 1.95,
			Catalyst:        "1月中下旬年度业绩快报 + 险资年末高股息配置窗口",
			CatalystDate:    addDays(38),
			Thesis:          "PB 0.93x 破净、股息率 4.75%，不良率 0.94%、核心一级资本充足率 14.07%，高息低波防御底仓首选。",
		},
		{
			Code:            "600690.SH",
			PureCode:        "600690",
			Name:            "海尔智家",
			Industry:        "家用电器",
			PoolType:        "A池·景气反转",
			Grade:           "A级",
			TotalScore:      77.5,
			Price:           20.33,
			PricePercentile: 19.0,
			PE:              10.60,
			PB:              1.58,
			Gxl:             5.71,
			SuggestedAction: "观察哨等待企稳",
			PlanPosition:    12,
			BuyZone:         "19.60~20.50",
			StopLoss:        18.80,
			Breakout:        21.60,
			Target1:         24.50,
			RiskRewardRatio: 2.73,
			Catalyst:        "消费以旧换新政策延续 + 年报高分红预案窗口",
			CatalystDate:    addDays(42),
			Thesis:          "PE 10.6x / 股息率 5.71% 底部安全垫极厚，经营现金流 97.52 亿；等待海外利润率与终端动销企稳信号确认后切入。",
		},
		{
			Code:            "300750.SZ",
			PureCode:        "300750",
			Name:            "宁德时代",
			Industry:        "电池储能",
			PoolType:        "A池·景气反转",
			Grade:           "A级",
			TotalScore:      78.0,
			Price:           277.00,
			PricePercentile: 26.0,
			PE:              15.10,
			PB:              3.44,
			Gxl:             3.02,
			SuggestedAction: "观察哨等待回踩",
			PlanPosition:    12,
			BuyZone:         "268.00~278.00",
			StopLoss:        254.00,
			Breakout:        292.00,
			Target1:         335.00,
			RiskRewardRatio: 2.52,
			Catalyst:        "全球储能出货放量 + 年报单位净利修复与现金流验证",
			CatalystDate:    addDays(45),
			Thesis:          "PE 15.1x / 股息率 3.02% 较参考值折价 22%；前三季归母 645.3 亿、经营现金流 616.25 亿。",
		},
		{
			Code:            "000400.SZ",
			PureCode:        "000400",
			Name:            "许继电气",
			Industry:        "特高压设备",
			PoolType:        "B池·事件/高低切",
			Grade:           "B级",
			TotalScore:      70.5,
			Price:           22.21,
			PricePercentile: 27.0,
			PE:              23.80,
			PB:              1.86,
			Gxl:             2.81,
			SuggestedAction: "观察哨等站稳MA20",
			PlanPosition:    10,
			BuyZone:         "21.20~22.30",
			StopLoss:        20.20,
			Breakout:        23.60,
			Target1:         26.80,
			RiskRewardRatio: 2.28,
			Catalyst:        "特高压直流项目集中交付确认 + 开年国网首批特高压招标",
			CatalystDate:    addDays(28),
			Thesis:          "市值约 226 亿弹性适中，前期业绩承压已充分消化；科技硬件退潮后的电网基建高低切弹性标的。",
		},
		{
			Code:            "600941.SH",
			PureCode:        "600941",
			Name:            "中国移动",
			Industry:        "通信运营",
			PoolType:        "防御池·高息低波",
			Grade:           "A级",
			TotalScore:      76.0,
			Price:           101.40,
			PricePercentile: 31.0,
			PE:              16.70,
			PB:              1.61,
			Gxl:             4.65,
			SuggestedAction: "观察哨逢低配底仓",
			PlanPosition:    10,
			BuyZone:         "98.00~101.50",
			StopLoss:        94.50,
			Breakout:        105.00,
			Target1:         115.00,
			RiskRewardRatio: 1.97,
			Catalyst:        "全年自由现金流与派息率指引披露",
			CatalystDate:    addDays(50),
			Thesis:          "股息率 4.65%，自由现金流 539 亿（同比 +111.6%）强势覆盖分红；适合震荡期回踩箱体下沿配置。",
		},
	}
}

// StockSearchFunc 便于单测注入的行情拉取函数签名
type StockSearchFunc func(ctx context.Context, keywords []string) (models.StockList, error)

// DailyStrategyManager 管理每日低位埋伏策略的刷新、本地归档与交易日定时自动更新
type DailyStrategyManager struct {
	mu           sync.RWMutex
	dataDir      string
	loc          *time.Location
	config       DailyScheduleConfig
	latest       *DailyStrategySnapshot
	refreshing   bool
	lastSlotKey  string
	nowFunc      func() time.Time
	searchFunc   StockSearchFunc
	stopCh       chan struct{}
	schedulerRun bool
}

var (
	globalDailyMu      sync.Mutex
	globalDailyManager *DailyStrategyManager
)

// GetDailyStrategyManager 获取或初始化全局每日策略管理器
func GetDailyStrategyManager(dataDir string) *DailyStrategyManager {
	globalDailyMu.Lock()
	defer globalDailyMu.Unlock()
	if dataDir == "" {
		dataDir = DefaultAmbushDataDir()
	}
	if globalDailyManager == nil || globalDailyManager.dataDir != dataDir {
		globalDailyManager = NewDailyStrategyManager(dataDir)
	}
	return globalDailyManager
}

// NewDailyStrategyManager 创建新的每日策略管理器实例
func NewDailyStrategyManager(dataDir string) *DailyStrategyManager {
	if dataDir == "" {
		dataDir = DefaultAmbushDataDir()
	}
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = time.FixedZone("CST", 8*3600)
	}
	m := &DailyStrategyManager{
		dataDir: dataDir,
		loc:     loc,
		config:  DefaultDailyScheduleConfig(),
		nowFunc: func() time.Time { return time.Now().In(loc) },
		searchFunc: func(ctx context.Context, keywords []string) (models.StockList, error) {
			found, err := NewSearcher(ctx).SearchStocks(ctx, keywords)
			if err != nil {
				return nil, err
			}
			list := make(models.StockList, 0, len(found))
			for _, st := range found {
				list = append(list, st)
			}
			return list, nil
		},
	}
	m.loadConfigFromDisk()
	m.loadLatestFromDisk()
	return m
}

func (m *DailyStrategyManager) latestFilePath() string {
	return filepath.Join(m.dataDir, "daily_strategy.json")
}

func (m *DailyStrategyManager) configFilePath() string {
	return filepath.Join(m.dataDir, "daily_schedule.json")
}

func (m *DailyStrategyManager) historyDir() string {
	return filepath.Join(m.dataDir, "daily_history")
}

func (m *DailyStrategyManager) loadConfigFromDisk() {
	raw, err := os.ReadFile(m.configFilePath())
	if err != nil {
		return
	}
	var cfg DailyScheduleConfig
	if err := json.Unmarshal(raw, &cfg); err == nil {
		cfg.Normalize()
		// 若仍为旧版默认 8 只列表，平滑补充新增的「C池·底部放量」默认标的
		if len(cfg.TrackedCodes) == 8 &&
			cfg.TrackedCodes[0] == "601117.SH" &&
			cfg.TrackedCodes[7] == "600941.SH" {
			cfg.TrackedCodes = DefaultDailyScheduleConfig().TrackedCodes
		}
		m.config = cfg
	}
}

func (m *DailyStrategyManager) saveConfigToDiskLocked() error {
	if err := os.MkdirAll(m.dataDir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(m.config, "", "  ")
	if err != nil {
		return err
	}
	tmp := m.configFilePath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, m.configFilePath())
}

func (m *DailyStrategyManager) loadLatestFromDisk() {
	raw, err := os.ReadFile(m.latestFilePath())
	if err != nil {
		return
	}
	var snap DailyStrategySnapshot
	if err := json.Unmarshal(raw, &snap); err == nil && len(snap.Items) > 0 {
		m.latest = &snap
	}
}

func (m *DailyStrategyManager) saveSnapshotToDisk(snap *DailyStrategySnapshot) error {
	if snap == nil {
		return nil
	}
	if err := os.MkdirAll(m.historyDir(), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	tmp := m.latestFilePath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, m.latestFilePath()); err != nil {
		return err
	}
	// 按日期归档最近策略快照
	if snap.StrategyDate != "" {
		histPath := filepath.Join(m.historyDir(), snap.StrategyDate+".json")
		histTmp := histPath + ".tmp"
		if err := os.WriteFile(histTmp, data, 0o600); err == nil {
			_ = os.Rename(histTmp, histPath)
		}
	}
	return nil
}

// GetConfig 返回当前调度配置
func (m *DailyStrategyManager) GetConfig() DailyScheduleConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	cfg := m.config
	cfg.UpdateTimes = append([]string(nil), m.config.UpdateTimes...)
	cfg.TrackedCodes = append([]string(nil), m.config.TrackedCodes...)
	return cfg
}

// UpdateConfig 更新并持久化每日调度配置
func (m *DailyStrategyManager) UpdateConfig(cfg DailyScheduleConfig) (DailyScheduleConfig, error) {
	cfg.Normalize()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.config = cfg
	if err := m.saveConfigToDiskLocked(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// GetLatest 返回当前策略快照（若本地尚无任何快照，即时生成当日初始快照）
func (m *DailyStrategyManager) GetLatest() *DailyStrategySnapshot {
	m.mu.RLock()
	snap := m.latest
	m.mu.RUnlock()
	if snap != nil {
		return snap
	}
	now := m.nowFunc()
	items := CuratedAmbushBaseline(now)
	initSnap := &DailyStrategySnapshot{
		StrategyDate:        now.Format("2006-01-02"),
		UpdatedAt:           now.Format("2006-01-02 15:04:05") + " CST",
		Source:              "baseline_init",
		TriggerReason:       "init",
		MarketRegime:        "bottom",
		RegimeLabel:         "冰点企稳 / 磨底期",
		RecommendedTotalPos: 70,
		Summary:             "已载入 8 只具体 A 股精选低位埋伏标的（含名称与证券编号）；点击「立即更新今日策略」或等待定时调度即可拉取当日实时行情重算四层评分。",
		LiveSuccessCount:    0,
		TotalCount:          len(items),
		Items:               items,
	}
	m.mu.Lock()
	if m.latest == nil {
		m.latest = initSnap
		_ = m.saveSnapshotToDisk(initSnap)
	}
	res := m.latest
	m.mu.Unlock()
	return res
}

// IsRefreshing 返回是否正在刷新中
func (m *DailyStrategyManager) IsRefreshing() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.refreshing
}

// ListHistoryDates 返回本地已归档的策略历史日期（倒序）
func (m *DailyStrategyManager) ListHistoryDates() []string {
	entries, err := os.ReadDir(m.historyDir())
	if err != nil {
		return []string{}
	}
	dates := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		dates = append(dates, strings.TrimSuffix(e.Name(), ".json"))
	}
	sort.Sort(sort.Reverse(sort.StringSlice(dates)))
	if len(dates) > 30 {
		dates = dates[:30]
	}
	return dates
}

// LoadHistoryByDate 读取指定日期的历史策略快照
func (m *DailyStrategyManager) LoadHistoryByDate(dateStr string) (*DailyStrategySnapshot, error) {
	clean := filepath.Base(strings.TrimSpace(dateStr))
	if clean == "" || strings.Contains(clean, "..") {
		return nil, fmt.Errorf("无效日期参数")
	}
	raw, err := os.ReadFile(filepath.Join(m.historyDir(), clean+".json"))
	if err != nil {
		return nil, err
	}
	var snap DailyStrategySnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return nil, err
	}
	return &snap, nil
}

// NextRunDescription 返回下一次自动更新计划说明（北京时间）
func (m *DailyStrategyManager) NextRunDescription() string {
	cfg := m.GetConfig()
	if !cfg.AutoUpdateEnabled {
		return "已暂停自动更新（仅手动刷新）"
	}
	now := m.nowFunc()
	for offset := 0; offset <= 7; offset++ {
		day := now.AddDate(0, 0, offset)
		wd := day.Weekday()
		if wd == time.Saturday || wd == time.Sunday {
			continue
		}
		for _, hm := range cfg.UpdateTimes {
			parsed, err := time.ParseInLocation("2006-01-02 15:04", day.Format("2006-01-02")+" "+hm, m.loc)
			if err != nil {
				continue
			}
			if parsed.After(now) {
				return fmt.Sprintf("%s CST（交易日 %s）", parsed.Format("2006-01-02 15:04"), strings.Join(cfg.UpdateTimes, " / "))
			}
		}
	}
	return fmt.Sprintf("每个交易日 %s CST", strings.Join(cfg.UpdateTimes, " / "))
}

func pureCodeFromAny(code string) string {
	c := strings.ToUpper(strings.TrimSpace(code))
	if idx := strings.Index(c, "."); idx > 0 {
		c = c[:idx]
	}
	c = strings.TrimPrefix(c, "SH")
	c = strings.TrimPrefix(c, "SZ")
	c = strings.TrimPrefix(c, "BJ")
	return c
}

func fullCodeWithExchange(code, pure, market string) string {
	if strings.Contains(code, ".") {
		return strings.ToUpper(code)
	}
	p := pure
	if p == "" {
		p = pureCodeFromAny(code)
	}
	mk := strings.ToUpper(strings.TrimSpace(market))
	if mk == "" && len(p) > 0 {
		switch p[0] {
		case '6':
			mk = "SH"
		case '0', '3':
			mk = "SZ"
		case '4', '8', '9':
			mk = "BJ"
		}
	}
	if mk != "" && p != "" {
		return p + "." + mk
	}
	return strings.ToUpper(code)
}

func actionFromReport(r AmbushReport) string {
	if r.Vetoed {
		return "触发排雷规避"
	}
	if r.BottomVolumeMatched && r.TotalScore >= 72 && r.RiskRewardRatio >= 1.8 {
		return "底部放量介入(底仓30%)"
	}
	if r.TotalScore >= 80 && r.AboveMA20 && r.RiskRewardRatio >= 2.0 {
		return "底仓30%介入"
	}
	if r.TotalScore >= 72 && r.RiskRewardRatio >= 1.8 {
		return "分批试探建仓"
	}
	if r.TotalScore >= 60 {
		return "观察哨等缩量回踩"
	}
	return "暂观望不介入"
}

func planPositionFromReport(r AmbushReport) float64 {
	if r.Vetoed {
		return 0
	}
	if r.TotalScore >= 82 {
		return 15
	}
	if r.TotalScore >= 72 {
		return 12
	}
	if r.TotalScore >= 60 {
		return 10
	}
	return 0
}

// RefreshDailyStrategy 执行一次完整的每日低位埋伏策略更新（拉取最新行情与四层漏斗重算，离线自动平滑回退）
func (m *DailyStrategyManager) RefreshDailyStrategy(ctx context.Context, triggerReason string) *DailyStrategySnapshot {
	m.mu.Lock()
	if m.refreshing && m.latest != nil {
		existing := m.latest
		m.mu.Unlock()
		return existing
	}
	m.refreshing = true
	cfg := m.config
	m.mu.Unlock()

	defer func() {
		m.mu.Lock()
		m.refreshing = false
		m.mu.Unlock()
	}()

	now := m.nowFunc()
	today := now.Format("2006-01-02")

	// 以 8 只真实基准标的建立元数据索引（用于保留催化日历与逻辑，同时支持用户自定义新增股票编号）
	baseline := CuratedAmbushBaseline(now)
	baseByPure := make(map[string]DailyStrategyItem, len(baseline))
	for _, it := range baseline {
		baseByPure[it.PureCode] = it
	}

	// 整理待更新的股票编号列表
	searchKeywords := make([]string, 0, len(cfg.TrackedCodes))
	orderedPures := make([]string, 0, len(cfg.TrackedCodes))
	seenPure := map[string]bool{}
	for _, raw := range cfg.TrackedCodes {
		p := pureCodeFromAny(raw)
		if p == "" || seenPure[p] {
			continue
		}
		seenPure[p] = true
		orderedPures = append(orderedPures, p)
		searchKeywords = append(searchKeywords, p)
	}

	// 控制超时，避免受限网络或数据源抖动长时间卡住本地客户端
	fetchCtx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()

	liveReports := map[string]AmbushReport{}
	liveErrMsgs := []string{}

	if len(searchKeywords) > 0 && m.searchFunc != nil {
		stocks, err := m.searchFunc(fetchCtx, searchKeywords)
		if err != nil {
			liveErrMsgs = append(liveErrMsgs, err.Error())
		} else if len(stocks) > 0 {
			analyzer := NewAmbushAnalyzer(DefaultAmbushOptions)
			for _, st := range stocks {
				rep := analyzer.Analyze(fetchCtx, st)
				p := pureCodeFromAny(rep.PureCode)
				if p == "" {
					p = pureCodeFromAny(rep.Code)
				}
				if p != "" {
					liveReports[p] = rep
				}
			}
		}
	}

	// 可选：同时执行一轮全市场低位埋伏扫描补充新标的
	extraItems := []DailyStrategyItem{}
	if cfg.IncludeMarketScan && fetchCtx.Err() == nil {
		filter := eastmoney.Filter{
			MinROE:            8,
			MinPBNewMRQ:       0.5,
			MinZXGXL:          1.0,
			MinTotalMarketCap: 80,
			MaxDebtAssetRatio: 65,
			ExcludeKCB:        true,
		}
		opts := DefaultAmbushOptions
		opts.MaxCandidates = 30
		opts.MinScore = 70
		if screenRes, err := ScreenAmbushStocks(fetchCtx, filter, opts); err == nil && len(screenRes.Reports) > 0 {
			for _, rep := range screenRes.Reports {
				p := pureCodeFromAny(rep.PureCode)
				if p == "" || seenPure[p] {
					continue
				}
				seenPure[p] = true
				extraItems = append(extraItems, reportToDailyItem(rep, nil, now))
				if len(extraItems) >= 5 {
					break
				}
			}
		}
	}

	items := make([]DailyStrategyItem, 0, len(orderedPures)+len(extraItems))
	liveCount := 0
	for _, p := range orderedPures {
		base, hasBase := baseByPure[p]
		if rep, ok := liveReports[p]; ok {
			var basePtr *DailyStrategyItem
			if hasBase {
				b := base
				basePtr = &b
			}
			item := reportToDailyItem(rep, basePtr, now)
			item.LiveUpdated = true
			items = append(items, item)
			liveCount++
		} else if hasBase {
			base.LiveUpdated = false
			items = append(items, base)
		}
	}
	items = append(items, extraItems...)

	// 兜底保证策略清单非空且全部包含具体股票名称与编号
	if len(items) == 0 {
		items = baseline
	}

	// 按综合评分降序排列（规避标的排后）
	sort.SliceStable(items, func(i, j int) bool {
		iVeto := items[i].Grade == "规避"
		jVeto := items[j].Grade == "规避"
		if iVeto != jVeto {
			return !iVeto
		}
		return items[i].TotalScore > items[j].TotalScore
	})

	source := "baseline_fallback"
	errNote := ""
	summary := ""
	if liveCount == len(orderedPures) && liveCount > 0 {
		source = "live_realtime"
		summary = fmt.Sprintf("已完成 %s 实时行情与财报四层漏斗重算（共更新 %d 只具体标的，含名称与编号），建议按 S/A 级优先顺序结合 3-4-3 纪律分批执行。", today, len(items))
	} else if liveCount > 0 {
		source = "live_partial"
		summary = fmt.Sprintf("已完成 %s 部分标的实时刷新（实时 %d 只 / 共 %d 只），其余沿用最近已核验基准标的。", today, liveCount, len(items))
		if len(liveErrMsgs) > 0 {
			errNote = strings.Join(liveErrMsgs, "；")
		}
	} else {
		source = "baseline_fallback"
		summary = fmt.Sprintf("已生成 %s 每日策略（共 %d 只具体 A 股标的，含完整名称与编号）。当前环境暂无法直连东方财富/新浪实时行情源，已自动平滑切换至本地精选基准策略池；在你本机联网运行客户端时将自动拉取当日最新收盘与盘中数据重算。", today, len(items))
		if len(liveErrMsgs) > 0 {
			errNote = "外部行情接口暂不可达：" + liveErrMsgs[0]
		} else {
			errNote = "外部行情接口暂不可达，已使用本地精选基准数据"
		}
	}

	// 根据高分标的占比给出当日大盘环境建议参考
	highScoreCount := 0
	for _, it := range items {
		if it.TotalScore >= 75 && it.Grade != "规避" {
			highScoreCount++
		}
	}
	regime := "bottom"
	regimeLabel := "冰点企稳 / 磨底期"
	recPos := 70.0
	if highScoreCount == 0 {
		regime = "overheat"
		regimeLabel = "高位分化 / 谨慎观察"
		recPos = 30.0
	} else if highScoreCount < len(items)/2 {
		regime = "rotation"
		regimeLabel = "震荡轮动 / 高低切"
		recPos = 60.0
	}

	snap := &DailyStrategySnapshot{
		StrategyDate:        today,
		UpdatedAt:           now.Format("2006-01-02 15:04:05") + " CST",
		Source:              source,
		TriggerReason:       triggerReason,
		MarketRegime:        regime,
		RegimeLabel:         regimeLabel,
		RecommendedTotalPos: recPos,
		Summary:             summary,
		LiveSuccessCount:    liveCount,
		TotalCount:          len(items),
		ErrorNote:           errNote,
		Items:               items,
	}

	m.mu.Lock()
	m.latest = snap
	m.mu.Unlock()
	if err := m.saveSnapshotToDisk(snap); err != nil {
		logging.Error(nil, "save daily strategy snapshot error: "+err.Error())
	}
	return snap
}

func reportToDailyItem(rep AmbushReport, base *DailyStrategyItem, now time.Time) DailyStrategyItem {
	pure := pureCodeFromAny(rep.PureCode)
	if pure == "" {
		pure = pureCodeFromAny(rep.Code)
	}
	fullCode := fullCodeWithExchange(rep.Code, pure, rep.Market)
	buyZone := fmt.Sprintf("%.2f~%.2f", rep.Price*0.97, rep.Price*1.01)
	if rep.BoxLow > 0 && rep.BoxLow < rep.Price {
		buyZone = fmt.Sprintf("%.2f~%.2f", rep.BoxLow, rep.Price)
	}

	item := DailyStrategyItem{
		Code:            fullCode,
		PureCode:        pure,
		Name:            rep.Name,
		Industry:        rep.Industry,
		PoolType:        rep.PoolType,
		Grade:           rep.Grade,
		TotalScore:      rep.TotalScore,
		Price:           rep.Price,
		PricePercentile: rep.PricePercentile,
		PE:              rep.PE,
		PB:              rep.PB,
		Gxl:             rep.Gxl,
		SuggestedAction: actionFromReport(rep),
		PlanPosition:    planPositionFromReport(rep),
		BuyZone:         buyZone,
		StopLoss:        rep.SuggestedStopLoss,
		Breakout:        rep.SuggestedBreakout,
		Target1:             rep.SuggestedTarget1,
		RiskRewardRatio:     rep.RiskRewardRatio,
		VolumeRatio:         rep.VolumeRatio,
		PeakVolumeRatio:     rep.PeakVolumeRatio,
		VolumeSignal:        rep.VolumeSignal,
		BottomVolumeMatched: rep.BottomVolumeMatched,
		Catalyst:            "跟踪财报预约窗口与底部放量突破信号",
		CatalystDate:        now.AddDate(0, 0, 30).Format("2006-01-02"),
		Thesis:              rep.Summary,
		LiveUpdated:         true,
	}
	if rep.FinaAppointPublishDate != "" && rep.FinaAppointPublishDate != "--" {
		item.Catalyst = "预约财报披露窗口（" + rep.FinaAppointPublishDate + "）"
		if len(rep.FinaAppointPublishDate) == 10 {
			item.CatalystDate = rep.FinaAppointPublishDate
		}
	}
	if base != nil {
		if item.Name == "" {
			item.Name = base.Name
		}
		if item.Industry == "" {
			item.Industry = base.Industry
		}
		if base.Catalyst != "" {
			item.Catalyst = base.Catalyst
		}
		if base.CatalystDate != "" {
			item.CatalystDate = base.CatalystDate
		}
	}
	return item
}

// StartScheduler 启动交易日每日定时自动更新协程（支持启动时过期补跑 + 每日盘前/盘后准点触发）
func (m *DailyStrategyManager) StartScheduler() {
	m.mu.Lock()
	if m.schedulerRun {
		m.mu.Unlock()
		return
	}
	m.schedulerRun = true
	m.stopCh = make(chan struct{})
	stopCh := m.stopCh
	m.mu.Unlock()

	// 客户端启动时，若今日策略尚未更新，后台自动补跑一次今日刷新
	go func() {
		cfg := m.GetConfig()
		if !cfg.UpdateOnStartupIfStale {
			return
		}
		today := m.nowFunc().Format("2006-01-02")
		m.mu.RLock()
		needRefresh := m.latest == nil || m.latest.StrategyDate != today || m.latest.Source == "baseline_init"
		m.mu.RUnlock()
		if needRefresh {
			m.RefreshDailyStrategy(context.Background(), "startup")
		}
	}()

	// 每 30 秒检查一次北京时间交易日定时槽位（默认 09:15 盘前、15:10 盘后）
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-ticker.C:
				m.checkAndRunScheduledSlot()
			}
		}
	}()
}

// StopScheduler 停止后台定时更新协程
func (m *DailyStrategyManager) StopScheduler() {
	m.mu.Lock()
	if m.schedulerRun && m.stopCh != nil {
		close(m.stopCh)
		m.schedulerRun = false
	}
	m.mu.Unlock()
}

func (m *DailyStrategyManager) checkAndRunScheduledSlot() {
	cfg := m.GetConfig()
	if !cfg.AutoUpdateEnabled {
		return
	}
	now := m.nowFunc()
	wd := now.Weekday()
	if wd == time.Saturday || wd == time.Sunday {
		return
	}
	hm := now.Format("15:04")
	matched := false
	for _, t := range cfg.UpdateTimes {
		if t == hm {
			matched = true
			break
		}
	}
	if !matched {
		return
	}
	slotKey := now.Format("2006-01-02") + " " + hm
	m.mu.Lock()
	if m.lastSlotKey == slotKey {
		m.mu.Unlock()
		return
	}
	m.lastSlotKey = slotKey
	m.mu.Unlock()

	m.RefreshDailyStrategy(context.Background(), "scheduled:"+hm)
}
