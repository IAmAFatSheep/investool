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
