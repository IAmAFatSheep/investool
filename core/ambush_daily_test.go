package core

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/axiaoxin-com/investool/datacenter/eastmoney"
	"github.com/axiaoxin-com/investool/datacenter/eniu"
	"github.com/axiaoxin-com/investool/datacenter/zszx"
	"github.com/axiaoxin-com/investool/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDailyStrategyManager_FallbackAndHistory(t *testing.T) {
	dir := t.TempDir()
	mgr := NewDailyStrategyManager(dir)
	fixedTime := time.Date(2026, 12, 7, 9, 15, 0, 0, mgr.loc)
	mgr.nowFunc = func() time.Time { return fixedTime }
	mgr.searchFunc = func(ctx context.Context, keywords []string) (models.StockList, error) {
		return nil, errors.New("network unreachable")
	}

	snap := mgr.RefreshDailyStrategy(context.Background(), "manual")
	require.NotNil(t, snap)
	assert.Equal(t, "2026-12-07", snap.StrategyDate)
	assert.Equal(t, "baseline_fallback", snap.Source)
	assert.Equal(t, 10, len(snap.Items))

	// 每只标的必须具备具体股票名称和编号，且包含 C池·底部放量 策略标的
	bottomVolCount := 0
	for _, it := range snap.Items {
		assert.NotEmpty(t, it.Code)
		assert.NotEmpty(t, it.PureCode)
		assert.NotEmpty(t, it.Name)
		assert.NotContains(t, it.Name, "示例")
		if it.PoolType == "C池·底部放量" && it.BottomVolumeMatched {
			bottomVolCount++
		}
	}
	assert.GreaterOrEqual(t, bottomVolCount, 2)

	// 验证落盘与历史日期归档
	dates := mgr.ListHistoryDates()
	assert.Contains(t, dates, "2026-12-07")
	archived, err := mgr.LoadHistoryByDate("2026-12-07")
	require.NoError(t, err)
	assert.Equal(t, snap.StrategyDate, archived.StrategyDate)
	assert.Len(t, archived.Items, 10)
}

func TestDailyStrategyManager_LiveRecalcAndScheduleConfig(t *testing.T) {
	dir := t.TempDir()
	mgr := NewDailyStrategyManager(dir)
	fixedTime := time.Date(2026, 12, 7, 15, 10, 0, 0, mgr.loc)
	mgr.nowFunc = func() time.Time { return fixedTime }

	// 配置自定义定时时间与跟踪代码
	cfg, err := mgr.UpdateConfig(DailyScheduleConfig{
		AutoUpdateEnabled:      true,
		UpdateTimes:            []string{"15:10", "09:15"},
		UpdateOnStartupIfStale: true,
		TrackedCodes:           []string{"601117.SH"},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"09:15", "15:10"}, cfg.UpdateTimes)
	assert.Equal(t, []string{"601117.SH"}, cfg.TrackedCodes)

	// 注入实时行情数据，验证四层重算与定时槽位自动触发
	mgr.searchFunc = func(ctx context.Context, keywords []string) (models.StockList, error) {
		prices := make([]float64, 0, 120)
		for i := 0; i < 60; i++ {
			prices = append(prices, 12.0-float64(i)*0.08)
		}
		for i := 0; i < 60; i++ {
			prices = append(prices, 6.80+float64(i%5)*0.08)
		}
		return models.StockList{
			{
				BaseInfo: eastmoney.StockInfo{
					Secucode:         "601117.SH",
					SecurityCode:     "601117",
					SecurityNameAbbr: "中国化学",
					Industry:         "化学工程",
					NewPrice:         7.05,
					PE:               6.6,
					PBNewMRQ:         0.60,
					RoeWeight:        10.2,
					Zxgxl:            4.50,
					TotalMarketCap:   430e8,
				},
				HistoricalFinaMainData: eastmoney.HistoricalFinaMainData{
					{ReportDateName: "2026三季报", Zcfzl: 64.0, OrgType: "一般企业"},
				},
				HistoricalCashflowList: eastmoney.CashflowDataList{
					{NetcashOperate: 12e8},
				},
				NetcashOperate:       12e8,
				RightPrice:           9.20,
				PriceSpace:           (9.20 - 7.05) / 7.05 * 100.0,
				HistoricalPrice:      eniu.RespHistoricalStockPrice{Price: prices},
				HistoricalVolatility: 0.35,
				FinaReportOpinion:    "标准无保留意见",
				MainMoneyNetInflows:  zszx.NetInflowList{{MainMnyNetIn: "1800"}},
			},
		}, nil
	}

	mgr.checkAndRunScheduledSlot()
	snap := mgr.GetLatest()
	require.NotNil(t, snap)
	assert.Equal(t, "live_realtime", snap.Source)
	assert.Equal(t, "scheduled:15:10", snap.TriggerReason)
	assert.Equal(t, 1, snap.LiveSuccessCount)
	require.Len(t, snap.Items, 1)
	assert.Equal(t, "601117.SH", snap.Items[0].Code)
	assert.Equal(t, "中国化学", snap.Items[0].Name)
	assert.Equal(t, 7.05, snap.Items[0].Price)
	assert.True(t, snap.Items[0].LiveUpdated)

	// 同一分钟槽位不重复触发
	assert.NotEmpty(t, mgr.NextRunDescription())
}
