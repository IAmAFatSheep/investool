package core

import (
	"context"
	"testing"

	"github.com/axiaoxin-com/investool/datacenter/eastmoney"
	"github.com/axiaoxin-com/investool/datacenter/eniu"
	"github.com/axiaoxin-com/investool/datacenter/zszx"
	"github.com/axiaoxin-com/investool/models"
	"github.com/stretchr/testify/assert"
)

func buildLowPositionPrices() []float64 {
	// 模拟 300 个交易日：从高位 30 元回落至 10 元，随后 60 日在 10.0 ~ 11.2 之间横盘筑底，最后站上 MA20 收 11.0
	prices := make([]float64, 0, 300)
	for i := 0; i < 200; i++ {
		p := 30.0 - float64(i)*0.10
		if p < 10.0 {
			p = 10.0
		}
		prices = append(prices, p)
	}
	// 中间 40 日在 10.0 ~ 10.8 震荡
	for i := 0; i < 40; i++ {
		if i%2 == 0 {
			prices = append(prices, 10.2)
		} else {
			prices = append(prices, 10.6)
		}
	}
	// 最近 60 日底部箱体收敛 10.3 ~ 11.1，最后 20 日不创新低且微幅抬升至 11.0
	for i := 0; i < 40; i++ {
		if i%2 == 0 {
			prices = append(prices, 10.4)
		} else {
			prices = append(prices, 10.8)
		}
	}
	for i := 0; i < 20; i++ {
		prices = append(prices, 10.7+float64(i)*0.015)
	}
	return prices
}

func TestAmbushAnalyzer_IdealLowPositionStock(t *testing.T) {
	ctx := context.Background()
	prices := buildLowPositionPrices()
	lastPrice := prices[len(prices)-1]

	inflows := make(zszx.NetInflowList, 0, 60)
	for i := 0; i < 60; i++ {
		val := "180.5"
		if i >= 20 {
			val = "-50.0"
		}
		inflows = append(inflows, zszx.NetInflow{MainMnyNetIn: val})
	}

	stock := models.Stock{
		BaseInfo: eastmoney.StockInfo{
			Secucode:         "600888.SH",
			SecurityCode:     "600888",
			SecurityNameAbbr: "低位优质",
			Industry:         "机械设备",
			RoeWeight:        11.5,
			Zxgxl:            3.2,
			PBNewMRQ:         1.4,
			PE:               14.5,
			TotalMarketCap:   180 * 1e8,
			NewPrice:         lastPrice,
		},
		HistoricalFinaMainData: eastmoney.HistoricalFinaMainData{
			{
				ReportDateName: "2025年报",
				Zcfzl:          42.5,
				OrgType:        "一般企业",
			},
		},
		HistoricalCashflowList: eastmoney.CashflowDataList{
			{NetcashOperate: 8.5 * 1e8},
		},
		NetcashOperate:         8.5 * 1e8,
		BYYSRatio:              0.98,
		FinaReportOpinion:      "标准无保留意见",
		FinaAppointPublishDate: "2026-04-28 00:00:00",
		RightPrice:             14.5,
		PriceSpace:             (14.5 - lastPrice) / lastPrice * 100.0,
		HistoricalVolatility:   0.38,
		HistoricalPrice: eniu.RespHistoricalStockPrice{
			Price: prices,
		},
		MainMoneyNetInflows: inflows,
	}

	analyzer := NewAmbushAnalyzer(DefaultAmbushOptions)
	report := analyzer.Analyze(ctx, stock)

	assert.False(t, report.Vetoed)
	assert.True(t, report.HasPriceHistory)
	assert.True(t, report.HasMainInflow)
	assert.Less(t, report.PricePercentile, 20.0)
	assert.Greater(t, report.DrawdownFromHigh, 60.0)
	assert.Less(t, report.MAConvergence, 5.0)
	assert.True(t, report.AboveMA20)
	assert.True(t, report.RecentNoNewLow)
	assert.Greater(t, report.MainInflow20D, 0.0)
	assert.GreaterOrEqual(t, report.TotalScore, 80.0)
	assert.Contains(t, []string{"S", "A"}, report.Grade)
	assert.Greater(t, report.SuggestedStopLoss, 0.0)
	assert.Less(t, report.SuggestedStopLoss, report.Price)
	assert.Greater(t, report.SuggestedTarget1, report.Price)
	assert.Greater(t, report.RiskRewardRatio, 1.5)
}

func TestAmbushAnalyzer_VetoedRiskStock(t *testing.T) {
	ctx := context.Background()
	stock := models.Stock{
		BaseInfo: eastmoney.StockInfo{
			Secucode:         "000999.SZ",
			SecurityCode:     "000999",
			SecurityNameAbbr: "*ST高危",
			Industry:         "综合",
			RoeWeight:        -5.0,
			TotalMarketCap:   20 * 1e8,
			NewPrice:         3.5,
		},
		HistoricalFinaMainData: eastmoney.HistoricalFinaMainData{
			{
				ReportDateName: "2025年报",
				Zcfzl:          88.5,
				OrgType:        "一般企业",
			},
		},
		HistoricalCashflowList: eastmoney.CashflowDataList{
			{NetcashOperate: -3.2 * 1e8},
		},
		NetcashOperate:    -3.2 * 1e8,
		FinaReportOpinion: "保留意见",
	}

	analyzer := NewAmbushAnalyzer(DefaultAmbushOptions)
	report := analyzer.Analyze(ctx, stock)

	assert.True(t, report.Vetoed)
	assert.Equal(t, "规避", report.Grade)
	assert.Equal(t, "规避", report.PoolType)
	assert.GreaterOrEqual(t, len(report.VetoReasons), 3)
}

func TestAmbushAnalyzer_BankExemptDebtAndCashflow(t *testing.T) {
	ctx := context.Background()
	stock := models.Stock{
		BaseInfo: eastmoney.StockInfo{
			Secucode:         "600036.SH",
			SecurityCode:     "600036",
			SecurityNameAbbr: "示例银行",
			Industry:         "银行",
			RoeWeight:        14.0,
			Zxgxl:            5.1,
			PBNewMRQ:         0.85,
			TotalMarketCap:   8000 * 1e8,
			NewPrice:         32.0,
		},
		HistoricalFinaMainData: eastmoney.HistoricalFinaMainData{
			{
				ReportDateName: "2025年报",
				Zcfzl:          91.2,
				OrgType:        "银行",
			},
		},
		FinaReportOpinion: "标准无保留意见",
		BYYSRatio:         1.0,
	}

	analyzer := NewAmbushAnalyzer(DefaultAmbushOptions)
	report := analyzer.Analyze(ctx, stock)

	assert.False(t, report.Vetoed)
	assert.GreaterOrEqual(t, report.SafetyScore, 20.0)
}

func buildBottomVolumeKlines(recentUp bool) eastmoney.KlineList {
	klines := make(eastmoney.KlineList, 0, 30)
	// 前 25 个交易日：底部地量横盘（均量 100000 手）
	for i := 0; i < 25; i++ {
		klines = append(klines, eastmoney.Kline{
			Date:         "2026-10-01",
			Open:         10.50,
			Close:        10.55,
			High:         10.70,
			Low:          10.40,
			Volume:       100000,
			PctChg:       0.48,
			TurnoverRate: 0.85,
		})
	}
	// 最近 5 个交易日：成交量放大至 200000~260000 手（约 2.2 倍）
	for i := 0; i < 5; i++ {
		openP, closeP, pct := 10.60, 10.95, 3.30
		if !recentUp {
			openP, closeP, pct = 10.95, 10.35, -5.48
		}
		klines = append(klines, eastmoney.Kline{
			Date:         "2026-12-01",
			Open:         openP,
			Close:        closeP,
			High:         11.05,
			Low:          10.30,
			Volume:       200000 + float64(i)*15000,
			PctChg:       pct,
			TurnoverRate: 2.15,
		})
	}
	return klines
}

func TestAmbushAnalyzer_BottomVolumeSurgeMatched(t *testing.T) {
	ctx := context.Background()
	prices := buildLowPositionPrices()
	lastPrice := prices[len(prices)-1]

	stock := models.Stock{
		BaseInfo: eastmoney.StockInfo{
			Secucode:         "600309.SH",
			SecurityCode:     "600309",
			SecurityNameAbbr: "万华化学",
			Industry:         "基础化工",
			RoeWeight:        14.5,
			Zxgxl:            2.95,
			PBNewMRQ:         2.45,
			PE:               14.2,
			TotalMarketCap:   2200 * 1e8,
			NewPrice:         lastPrice,
		},
		HistoricalFinaMainData: eastmoney.HistoricalFinaMainData{
			{ReportDateName: "2026三季报", Zcfzl: 58.0, OrgType: "一般企业"},
		},
		HistoricalCashflowList: eastmoney.CashflowDataList{
			{NetcashOperate: 180 * 1e8},
		},
		NetcashOperate:    180 * 1e8,
		BYYSRatio:         0.99,
		FinaReportOpinion: "标准无保留意见",
		RightPrice:        14.8,
		PriceSpace:        (14.8 - lastPrice) / lastPrice * 100.0,
		HistoricalPrice:   eniu.RespHistoricalStockPrice{Price: prices},
		HistoricalKlines:  buildBottomVolumeKlines(true),
	}

	opts := DefaultAmbushOptions
	opts.StrategyMode = "bottom_volume"
	report := NewAmbushAnalyzer(opts).Analyze(ctx, stock)

	assert.False(t, report.Vetoed)
	assert.True(t, report.HasVolumeData)
	assert.True(t, report.BottomVolumeMatched)
	assert.GreaterOrEqual(t, report.VolumeRatio, 2.0)
	assert.GreaterOrEqual(t, report.PeakVolumeRatio, 2.5)
	assert.Equal(t, 5, report.UpVolumeDays)
	assert.Equal(t, "C池·底部放量", report.PoolType)
	assert.Contains(t, report.VolumeSignal, "底部放量启动")
	assert.Contains(t, report.Summary, "底部近期放量明显")
}

func TestAmbushAnalyzer_BottomVolumeDistributionRejected(t *testing.T) {
	ctx := context.Background()
	prices := buildLowPositionPrices()
	lastPrice := prices[len(prices)-1]

	stock := models.Stock{
		BaseInfo: eastmoney.StockInfo{
			Secucode:         "600309.SH",
			SecurityCode:     "600309",
			SecurityNameAbbr: "万华化学",
			Industry:         "基础化工",
			RoeWeight:        14.5,
			TotalMarketCap:   2200 * 1e8,
			NewPrice:         lastPrice,
		},
		HistoricalPrice:  eniu.RespHistoricalStockPrice{Price: prices},
		HistoricalKlines: buildBottomVolumeKlines(false),
	}

	opts := DefaultAmbushOptions
	opts.StrategyMode = "bottom_volume"
	report := NewAmbushAnalyzer(opts).Analyze(ctx, stock)

	assert.True(t, report.HasVolumeData)
	assert.False(t, report.BottomVolumeMatched)
	assert.Equal(t, 5, report.DownVolumeDays)
	assert.Contains(t, report.VolumeSignal, "放量偏阴")
}
