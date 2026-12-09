// 低位埋伏策略分析与筛选引擎

package core

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"

	"github.com/axiaoxin-com/goutils"
	"github.com/axiaoxin-com/investool/datacenter"
	"github.com/axiaoxin-com/investool/datacenter/eastmoney"
	"github.com/axiaoxin-com/investool/models"
	"github.com/axiaoxin-com/logging"
	"github.com/spf13/viper"
)

// AmbushOptions 低位埋伏四层漏斗参数
type AmbushOptions struct {
	// 策略类型: balanced(均衡), reversal(A池·景气反转), rotation(B池·事件高低切), dividend(高息防御), bottom_volume(C池·底部放量)
	StrategyMode string `json:"strategy_mode" form:"ambush_strategy_mode"`

	// 第1层：一票否决排雷
	StrictAudit                    bool    `json:"strict_audit"                       form:"ambush_strict_audit"`
	ExcludeST                      bool    `json:"exclude_st"                         form:"ambush_exclude_st"`
	MaxDebtAssetRatio              float64 `json:"max_debt_asset_ratio"               form:"ambush_max_debt_asset_ratio"`
	RequirePositiveOperateCashflow bool    `json:"require_positive_operate_cashflow"  form:"ambush_require_positive_operate_cashflow"`
	MinBYYSRatio                   float64 `json:"min_byys_ratio"                     form:"ambush_min_byys_ratio"`
	MaxBYYSRatio                   float64 `json:"max_byys_ratio"                     form:"ambush_max_byys_ratio"`
	MinMarketCap                   float64 `json:"min_market_cap"                     form:"ambush_min_market_cap"`
	MaxMarketCap                   float64 `json:"max_market_cap"                     form:"ambush_max_market_cap"`

	// 第2层：真低位锚定
	LookbackDays        int     `json:"lookback_days"          form:"ambush_lookback_days"`
	MaxPricePercentile  float64 `json:"max_price_percentile"   form:"ambush_max_price_percentile"`
	MinDrawdownFromHigh float64 `json:"min_drawdown_from_high" form:"ambush_min_drawdown_from_high"`
	MinPriceSpace       float64 `json:"min_price_space"        form:"ambush_min_price_space"`
	MinROE              float64 `json:"min_roe"                form:"ambush_min_roe"`
	MinGxl              float64 `json:"min_gxl"                form:"ambush_min_gxl"`

	// 第3层：底部形态与均线结构
	BoxDays          int     `json:"box_days"           form:"ambush_box_days"`
	MaxBoxAmplitude  float64 `json:"max_box_amplitude"  form:"ambush_max_box_amplitude"`
	MaxMAConvergence float64 `json:"max_ma_convergence" form:"ambush_max_ma_convergence"`
	RequireAboveMA20 bool    `json:"require_above_ma20" form:"ambush_require_above_ma20"`
	MaxHV            float64 `json:"max_hv"             form:"ambush_max_hv"`

	// 底部近期放量策略参数（C池·底部放量）
	RequireBottomVolume bool    `json:"require_bottom_volume" form:"ambush_require_bottom_volume"`
	RecentVolumeDays    int     `json:"recent_volume_days"    form:"ambush_recent_volume_days"`
	BaseVolumeDays      int     `json:"base_volume_days"      form:"ambush_base_volume_days"`
	MinVolumeRatio      float64 `json:"min_volume_ratio"      form:"ambush_min_volume_ratio"`
	MinPeakVolumeRatio  float64 `json:"min_peak_volume_ratio" form:"ambush_min_peak_volume_ratio"`

	// 第4层：资金与筛选门槛
	RequirePositiveMainInflow20D bool    `json:"require_positive_main_inflow_20d" form:"ambush_require_positive_main_inflow_20d"`
	MinScore                     float64 `json:"min_score"                        form:"ambush_min_score"`
	FilterVetoed                 bool    `json:"filter_vetoed"                    form:"ambush_filter_vetoed"`
	MaxCandidates                int     `json:"max_candidates"                   form:"ambush_max_candidates"`
}

// DefaultAmbushOptions 默认低位埋伏参数（均衡模式）
var DefaultAmbushOptions = AmbushOptions{
	StrategyMode:                   "balanced",
	StrictAudit:                    true,
	ExcludeST:                      true,
	MaxDebtAssetRatio:              65.0,
	RequirePositiveOperateCashflow: true,
	MinBYYSRatio:                   0.80,
	MaxBYYSRatio:                   1.20,
	MinMarketCap:                   50.0,
	MaxMarketCap:                   0.0,
	LookbackDays:                   500,
	MaxPricePercentile:             35.0,
	MinDrawdownFromHigh:            25.0,
	MinPriceSpace:                  0.0,
	MinROE:                         5.0,
	MinGxl:                         0.0,
	BoxDays:                        60,
	MaxBoxAmplitude:                35.0,
	MaxMAConvergence:               8.0,
	RequireAboveMA20:               false,
	MaxHV:                          0.85,
	RequireBottomVolume:            false,
	RecentVolumeDays:               5,
	BaseVolumeDays:                 20,
	MinVolumeRatio:                 1.5,
	MinPeakVolumeRatio:             1.8,
	RequirePositiveMainInflow20D:   false,
	MinScore:                       60.0,
	FilterVetoed:                   true,
	MaxCandidates:                  100,
}

// Normalize 补全合理边界，避免 0 或异常值导致计算失真
func (o *AmbushOptions) Normalize() {
	if o.StrategyMode == "" {
		o.StrategyMode = "balanced"
	}
	if o.StrategyMode == "bottom_volume" {
		o.RequireBottomVolume = true
	}
	if o.LookbackDays < 60 {
		o.LookbackDays = 500
	}
	if o.BoxDays < 20 {
		o.BoxDays = 60
	}
	if o.MaxPricePercentile <= 0 || o.MaxPricePercentile > 100 {
		o.MaxPricePercentile = 35.0
	}
	if o.MaxBoxAmplitude <= 0 {
		o.MaxBoxAmplitude = 35.0
	}
	if o.MaxMAConvergence <= 0 {
		o.MaxMAConvergence = 8.0
	}
	if o.MaxDebtAssetRatio <= 0 {
		o.MaxDebtAssetRatio = 65.0
	}
	if o.MaxHV <= 0 {
		o.MaxHV = 0.85
	}
	if o.MinBYYSRatio <= 0 {
		o.MinBYYSRatio = 0.80
	}
	if o.MaxBYYSRatio <= o.MinBYYSRatio {
		o.MaxBYYSRatio = 1.20
	}
	if o.RecentVolumeDays < 2 || o.RecentVolumeDays > 20 {
		o.RecentVolumeDays = 5
	}
	if o.BaseVolumeDays < 10 || o.BaseVolumeDays > 120 {
		o.BaseVolumeDays = 20
	}
	if o.MinVolumeRatio <= 0 {
		o.MinVolumeRatio = 1.5
	}
	if o.MinPeakVolumeRatio <= 0 {
		o.MinPeakVolumeRatio = 1.8
	}
	if o.MaxCandidates <= 0 {
		o.MaxCandidates = 100
	}
	if o.MaxCandidates > 300 {
		o.MaxCandidates = 300
	}
}

// AmbushCheckItem 单项埋伏检查详情
type AmbushCheckItem struct {
	Layer  string `json:"layer"`
	Name   string `json:"name"`
	Value  string `json:"value"`
	Passed bool   `json:"passed"`
	Veto   bool   `json:"veto"`
	Tip    string `json:"tip"`
}

// AmbushReport 单只股票的低位埋伏诊断报告
type AmbushReport struct {
	// 基础信息
	Code                   string  `json:"code"`
	PureCode               string  `json:"pure_code"`
	Market                 string  `json:"market"`
	Name                   string  `json:"name"`
	Industry               string  `json:"industry"`
	Keywords               string  `json:"keywords"`
	Price                  float64 `json:"price"`
	MarketCapYi            float64 `json:"market_cap_yi"`
	PE                     float64 `json:"pe"`
	PB                     float64 `json:"pb"`
	ROE                    float64 `json:"roe"`
	Gxl                    float64 `json:"gxl"`
	DebtRatio              float64 `json:"debt_ratio"`
	BYYSRatio              float64 `json:"byys_ratio"`
	RightPrice             float64 `json:"right_price"`
	PriceSpace             float64 `json:"price_space"`
	HV                     float64 `json:"hv"`
	AuditOpinion           string  `json:"audit_opinion"`
	ValueTotalScore        string  `json:"value_total_score"`
	IndustryValuationScore string  `json:"industry_valuation_score"`
	FinaReportName         string  `json:"fina_report_name"`
	FinaAppointPublishDate string  `json:"fina_appoint_publish_date"`
	OrgRating              string  `json:"org_rating"`

	// 历史价格与形态结构
	HasPriceHistory  bool    `json:"has_price_history"`
	LookbackDaysUsed int     `json:"lookback_days_used"`
	PricePercentile  float64 `json:"price_percentile"`
	DrawdownFromHigh float64 `json:"drawdown_from_high"`
	LookbackHigh     float64 `json:"lookback_high"`
	LookbackLow      float64 `json:"lookback_low"`
	BoxLow           float64 `json:"box_low"`
	BoxHigh          float64 `json:"box_high"`
	BoxAmplitude     float64 `json:"box_amplitude"`
	MA5              float64 `json:"ma5"`
	MA10             float64 `json:"ma10"`
	MA20             float64 `json:"ma20"`
	MA60             float64 `json:"ma60"`
	MAConvergence    float64 `json:"ma_convergence"`
	AboveMA20        bool    `json:"above_ma20"`
	RecentNoNewLow   bool    `json:"recent_no_new_low"`

	// 资金面与底部量能特征
	HasMainInflow         bool    `json:"has_main_inflow"`
	MainInflow5D          float64 `json:"main_inflow_5d"`
	MainInflow20D         float64 `json:"main_inflow_20d"`
	MainInflow60D         float64 `json:"main_inflow_60d"`
	InflowTurningPositive bool    `json:"inflow_turning_positive"`

	HasVolumeData       bool    `json:"has_volume_data"`
	RecentAvgVolume     float64 `json:"recent_avg_volume"`
	BaseAvgVolume       float64 `json:"base_avg_volume"`
	VolumeRatio         float64 `json:"volume_ratio"`
	PeakVolumeRatio     float64 `json:"peak_volume_ratio"`
	UpVolumeDays        int     `json:"up_volume_days"`
	DownVolumeDays      int     `json:"down_volume_days"`
	AvgTurnoverRate     float64 `json:"avg_turnover_rate"`
	BottomVolumeMatched bool    `json:"bottom_volume_matched"`
	VolumeSignal        string  `json:"volume_signal"`

	// 四层评分与结论
	Vetoed            bool              `json:"vetoed"`
	VetoReasons       []string          `json:"veto_reasons"`
	SafetyScore       float64           `json:"safety_score"`
	ValuationScore    float64           `json:"valuation_score"`
	StructureScore    float64           `json:"structure_score"`
	CatalystFlowScore float64           `json:"catalyst_flow_score"`
	TotalScore        float64           `json:"total_score"`
	Grade             string            `json:"grade"`
	PoolType          string            `json:"pool_type"`
	Checks            []AmbushCheckItem `json:"checks"`

	// 交易参考位
	SuggestedStopLoss float64 `json:"suggested_stop_loss"`
	SuggestedBreakout float64 `json:"suggested_breakout"`
	SuggestedTarget1  float64 `json:"suggested_target_1"`
	RiskRewardRatio   float64 `json:"risk_reward_ratio"`
	Summary           string  `json:"summary"`
}

// AmbushAnalyzer 低位埋伏分析器
type AmbushAnalyzer struct {
	Options AmbushOptions
}

// NewAmbushAnalyzer 创建低位埋伏分析器
func NewAmbushAnalyzer(opts AmbushOptions) *AmbushAnalyzer {
	opts.Normalize()
	return &AmbushAnalyzer{Options: opts}
}

// Analyze 对单只股票执行四层低位埋伏诊断
func (a *AmbushAnalyzer) Analyze(ctx context.Context, stock models.Stock) AmbushReport {
	opts := a.Options
	price := sanitizeFloat(stock.GetPrice())
	if price < 0 {
		price = 0
	}
	marketCapYi := sanitizeFloat(stock.BaseInfo.TotalMarketCap / 1e8)

	pureCode := stock.BaseInfo.SecurityCode
	market := ""
	if parts := strings.Split(stock.BaseInfo.Secucode, "."); len(parts) == 2 {
		if pureCode == "" {
			pureCode = parts[0]
		}
		market = parts[1]
	}

	var debtRatio float64
	var finaReportName string
	if len(stock.HistoricalFinaMainData) > 0 {
		debtRatio = sanitizeFloat(stock.HistoricalFinaMainData[0].Zcfzl)
		finaReportName = stock.HistoricalFinaMainData[0].ReportDateName
	} else {
		debtRatio = sanitizeFloat(stock.BaseInfo.DebtAssetRatio)
	}

	appointDate := "--"
	if fields := strings.Fields(stock.FinaAppointPublishDate); len(fields) > 0 {
		appointDate = fields[0]
	}

	auditOpinion := stock.FinaReportOpinion
	if auditOpinion == "" {
		auditOpinion = "暂无数据"
	}

	report := AmbushReport{
		Code:                   stock.BaseInfo.Secucode,
		PureCode:               pureCode,
		Market:                 market,
		Name:                   stock.BaseInfo.SecurityNameAbbr,
		Industry:               stock.BaseInfo.Industry,
		Keywords:               stock.CompanyProfile.KeywordsString(),
		Price:                  round2(price),
		MarketCapYi:            round2(marketCapYi),
		PE:                     round2(sanitizeFloat(stock.BaseInfo.PE)),
		PB:                     round2(sanitizeFloat(stock.BaseInfo.PBNewMRQ)),
		ROE:                    round2(sanitizeFloat(stock.BaseInfo.RoeWeight)),
		Gxl:                    round2(sanitizeFloat(stock.BaseInfo.Zxgxl)),
		DebtRatio:              round2(debtRatio),
		BYYSRatio:              round2(sanitizeFloat(stock.BYYSRatio)),
		RightPrice:             round2(sanitizeFloat(stock.RightPrice)),
		PriceSpace:             round2(sanitizeFloat(stock.PriceSpace)),
		HV:                     round2(sanitizeFloat(stock.HistoricalVolatility)),
		AuditOpinion:           auditOpinion,
		ValueTotalScore:        stock.JZPG.GetValueTotalScore(),
		IndustryValuationScore: stock.JZPG.GetValuationScore(),
		FinaReportName:         finaReportName,
		FinaAppointPublishDate: appointDate,
		OrgRating:              stock.OrgRatingList.String(),
		VetoReasons:            []string{},
		Checks:                 []AmbushCheckItem{},
	}

	isFinancial := goutils.IsStrInSlice(stock.GetOrgType(), []string{"银行", "保险"})

	// =========================================================
	// 第 1 层：一票否决排雷（满分 25 分）
	// =========================================================
	safetyScore := 0.0

	// 1.1 ST/退市风险排除
	isST := strings.Contains(strings.ToUpper(report.Name), "ST") || strings.Contains(report.Name, "退")
	if isST {
		veto := opts.ExcludeST
		report.Checks = append(report.Checks, AmbushCheckItem{
			Layer:  "第1层·排雷",
			Name:   "风险警示排除",
			Value:  report.Name,
			Passed: false,
			Veto:   veto,
			Tip:    "包含ST或退市风险标识，不适合低位埋伏",
		})
		if veto {
			report.Vetoed = true
			report.VetoReasons = append(report.VetoReasons, "存在ST/退市风险标识")
		}
	} else {
		safetyScore += 5
		report.Checks = append(report.Checks, AmbushCheckItem{
			Layer:  "第1层·排雷",
			Name:   "风险警示排除",
			Value:  "正常上市标的",
			Passed: true,
			Tip:    "非ST/退市警示标的",
		})
	}

	// 1.2 审计意见
	auditOK := stock.FinaReportOpinion == "" || stock.FinaReportOpinion == "标准无保留意见"
	if auditOK {
		safetyScore += 5
	} else if opts.StrictAudit {
		report.Vetoed = true
		report.VetoReasons = append(report.VetoReasons, "财报审计意见异常: "+stock.FinaReportOpinion)
	}
	report.Checks = append(report.Checks, AmbushCheckItem{
		Layer:  "第1层·排雷",
		Name:   "财报审计意见",
		Value:  auditOpinion,
		Passed: auditOK,
		Veto:   !auditOK && opts.StrictAudit,
		Tip:    "非标准无保留意见一票否决",
	})

	// 1.3 资产负债率（金融股豁免）
	debtOK := isFinancial || debtRatio <= opts.MaxDebtAssetRatio
	debtVal := fmt.Sprintf("%.2f%%", debtRatio)
	if isFinancial {
		debtVal = fmt.Sprintf("%.2f%%（金融豁免）", debtRatio)
	}
	if debtOK {
		safetyScore += 5
	} else if debtRatio > opts.MaxDebtAssetRatio+15 {
		report.Vetoed = true
		report.VetoReasons = append(report.VetoReasons, fmt.Sprintf("资产负债率过高(%.1f%%)", debtRatio))
	}
	report.Checks = append(report.Checks, AmbushCheckItem{
		Layer:  "第1层·排雷",
		Name:   "资产负债率",
		Value:  debtVal,
		Passed: debtOK,
		Veto:   !isFinancial && debtRatio > opts.MaxDebtAssetRatio+15,
		Tip:    fmt.Sprintf("非金融股建议 ≤ %.1f%%", opts.MaxDebtAssetRatio),
	})

	// 1.4 经营现金流（金融股豁免）
	hasCashflow := len(stock.HistoricalCashflowList) > 0
	cfOK := isFinancial || !hasCashflow || stock.NetcashOperate > 0
	cfVal := "暂无数据"
	if isFinancial {
		cfVal = "金融股豁免"
	} else if hasCashflow {
		cfVal = goutils.YiWanString(stock.NetcashOperate)
	}
	if cfOK {
		if hasCashflow || isFinancial {
			safetyScore += 5
		} else {
			safetyScore += 2.5
		}
	} else if opts.RequirePositiveOperateCashflow && !isFinancial && debtRatio > opts.MaxDebtAssetRatio {
		report.Vetoed = true
		report.VetoReasons = append(report.VetoReasons, "高负债且经营现金流为负")
	}
	report.Checks = append(report.Checks, AmbushCheckItem{
		Layer:  "第1层·排雷",
		Name:   "经营现金流净额",
		Value:  cfVal,
		Passed: cfOK,
		Veto:   opts.RequirePositiveOperateCashflow && !isFinancial && hasCashflow && stock.NetcashOperate <= 0 && debtRatio > opts.MaxDebtAssetRatio,
		Tip:    "高负债叠加上期经营现金流为负易踩资金链雷",
	})

	// 1.5 市值与本业营收比
	capOK := marketCapYi >= opts.MinMarketCap && (opts.MaxMarketCap <= 0 || marketCapYi <= opts.MaxMarketCap)
	byysValid := report.BYYSRatio != 0
	byysOK := !byysValid || (report.BYYSRatio >= opts.MinBYYSRatio && report.BYYSRatio <= opts.MaxBYYSRatio)
	if capOK {
		safetyScore += 3
	}
	if byysOK {
		safetyScore += 2
	}
	capTip := fmt.Sprintf("建议总市值 ≥ %.0f 亿", opts.MinMarketCap)
	if opts.MaxMarketCap > 0 {
		capTip = fmt.Sprintf("目标市值区间 %.0f ~ %.0f 亿", opts.MinMarketCap, opts.MaxMarketCap)
	}
	report.Checks = append(report.Checks, AmbushCheckItem{
		Layer:  "第1层·排雷",
		Name:   "市值与本业占比",
		Value:  fmt.Sprintf("市值 %.1f亿 / 本业比 %.0f%%", marketCapYi, report.BYYSRatio*100),
		Passed: capOK && byysOK,
		Tip:    capTip + fmt.Sprintf("；本业比 %.0f%%~%.0f%%", opts.MinBYYSRatio*100, opts.MaxBYYSRatio*100),
	})

	report.SafetyScore = round2(safetyScore)

	// =========================================================
	// 第 2 层：真低位锚定与安全边际（满分 30 分）
	// =========================================================
	valuationScore := 0.0

	prices := extractValidPrices(stock.HistoricalPrice.Price)
	if len(prices) < 20 && len(stock.HistoricalKlines) >= 20 {
		klineCloses := make([]float64, 0, len(stock.HistoricalKlines))
		for _, k := range stock.HistoricalKlines {
			if k.Close > 0 {
				klineCloses = append(klineCloses, k.Close)
			}
		}
		prices = extractValidPrices(klineCloses)
	}
	if len(prices) >= 20 {
		report.HasPriceHistory = true
		if price <= 0 {
			price = prices[len(prices)-1]
			report.Price = round2(price)
		}
		lookback := opts.LookbackDays
		if lookback > len(prices) {
			lookback = len(prices)
		}
		report.LookbackDaysUsed = lookback
		window := prices[len(prices)-lookback:]
		hi, lo := minMax(window)
		report.LookbackHigh = round2(hi)
		report.LookbackLow = round2(lo)

		// 历史价格分位 (0~100%)
		if hi > lo {
			pct := (price - lo) / (hi - lo) * 100.0
			report.PricePercentile = round2(clamp(pct, 0, 100))
		}
		// 自阶段高点回撤 (%)
		if hi > 0 {
			dd := (hi - price) / hi * 100.0
			report.DrawdownFromHigh = round2(clamp(dd, 0, 100))
		}

		pctOK := report.PricePercentile <= opts.MaxPricePercentile
		if report.PricePercentile <= 20 {
			valuationScore += 12
		} else if pctOK {
			valuationScore += 9
		} else if report.PricePercentile <= opts.MaxPricePercentile+15 {
			valuationScore += 4
		}
		report.Checks = append(report.Checks, AmbushCheckItem{
			Layer:  "第2层·真低位",
			Name:   fmt.Sprintf("近%d日价格历史分位", lookback),
			Value:  fmt.Sprintf("%.1f%%（区间 %.2f ~ %.2f）", report.PricePercentile, report.LookbackLow, report.LookbackHigh),
			Passed: pctOK,
			Tip:    fmt.Sprintf("目标 ≤ %.0f%%，越低赔率越高", opts.MaxPricePercentile),
		})

		ddOK := report.DrawdownFromHigh >= opts.MinDrawdownFromHigh
		if ddOK {
			valuationScore += 5
		} else if report.DrawdownFromHigh >= opts.MinDrawdownFromHigh*0.6 {
			valuationScore += 2.5
		}
		report.Checks = append(report.Checks, AmbushCheckItem{
			Layer:  "第2层·真低位",
			Name:   "自阶段高点回撤",
			Value:  fmt.Sprintf("-%.1f%%", report.DrawdownFromHigh),
			Passed: ddOK,
			Tip:    fmt.Sprintf("建议充分回调 ≥ %.0f%%，避免追高", opts.MinDrawdownFromHigh),
		})
	} else {
		report.Checks = append(report.Checks, AmbushCheckItem{
			Layer:  "第2层·真低位",
			Name:   "历史价格分位",
			Value:  "历史行情不足",
			Passed: false,
			Tip:    "缺少足够历史日线数据，需手动核对周线位置",
		})
	}

	// 2.3 合理价折价空间 & 综合估值
	hasRightPrice := report.RightPrice > 0
	spaceOK := !hasRightPrice || report.PriceSpace >= opts.MinPriceSpace
	if hasRightPrice {
		if report.PriceSpace >= 20 {
			valuationScore += 7
		} else if report.PriceSpace >= opts.MinPriceSpace {
			valuationScore += 5
		} else if report.PriceSpace > -10 {
			valuationScore += 2
		}
	} else {
		// 无合理价时看行业估值与四率估值
		lowValCount := 0
		for _, v := range stock.ValuationMap {
			if v == "估值较低" || v == "估值适中" {
				lowValCount++
			}
		}
		if lowValCount >= 2 || report.IndustryValuationScore == "低于行业均值水平" {
			valuationScore += 4
		}
	}
	spaceVal := "暂缺合理价"
	if hasRightPrice {
		spaceVal = fmt.Sprintf("合理价 %.2f（空间 %+.1f%%）", report.RightPrice, report.PriceSpace)
	}
	report.Checks = append(report.Checks, AmbushCheckItem{
		Layer:  "第2层·真低位",
		Name:   "估值折价安全垫",
		Value:  spaceVal,
		Passed: spaceOK,
		Tip:    fmt.Sprintf("合理价空间建议 ≥ %.0f%%；行业估值：%s", opts.MinPriceSpace, nonEmpty(report.IndustryValuationScore, "--")),
	})

	// 2.4 盈利防御垫（ROE & 股息率）
	roeOK := report.ROE >= opts.MinROE
	gxlOK := report.Gxl >= opts.MinGxl
	if roeOK {
		valuationScore += 4
	} else if report.ROE > 0 {
		valuationScore += 1.5
	}
	if report.Gxl >= 3.0 {
		valuationScore += 2
	} else if gxlOK && report.Gxl > 0 {
		valuationScore += 1
	}
	report.Checks = append(report.Checks, AmbushCheckItem{
		Layer:  "第2层·真低位",
		Name:   "盈利与股息防御垫",
		Value:  fmt.Sprintf("ROE %.2f%% / 股息率 %.2f%% / PB %.2f", report.ROE, report.Gxl, report.PB),
		Passed: roeOK && gxlOK,
		Tip:    fmt.Sprintf("ROE ≥ %.1f%%，股息率 ≥ %.1f%% 可提供底部安全垫", opts.MinROE, opts.MinGxl),
	})

	report.ValuationScore = round2(clamp(valuationScore, 0, 30))

	// =========================================================
	// 第 3 层：底部箱体与均线结构（满分 25 分）
	// =========================================================
	structureScore := 0.0
	if len(prices) >= 20 {
		boxDays := opts.BoxDays
		if boxDays > len(prices) {
			boxDays = len(prices)
		}
		boxSlice := prices[len(prices)-boxDays:]
		boxHi, boxLo := minMax(boxSlice)
		report.BoxHigh = round2(boxHi)
		report.BoxLow = round2(boxLo)
		if boxLo > 0 {
			report.BoxAmplitude = round2((boxHi - boxLo) / boxLo * 100.0)
		}

		// 近 20 日未创新低，验证止跌筑底而非下跌中继
		recentDays := 20
		if recentDays > len(boxSlice) {
			recentDays = len(boxSlice)
		}
		_, recentLo := minMax(boxSlice[len(boxSlice)-recentDays:])
		report.RecentNoNewLow = recentLo > boxLo*1.005 || (len(boxSlice) >= 40 && recentLo >= boxLo*0.995 && price > boxLo*1.02)

		// 均线计算
		report.MA5 = round2(movingAverage(prices, 5))
		report.MA10 = round2(movingAverage(prices, 10))
		report.MA20 = round2(movingAverage(prices, 20))
		report.MA60 = round2(movingAverage(prices, 60))
		report.AboveMA20 = report.MA20 > 0 && price >= report.MA20*0.99

		maList := []float64{}
		for _, v := range []float64{report.MA5, report.MA10, report.MA20, report.MA60} {
			if v > 0 {
				maList = append(maList, v)
			}
		}
		if len(maList) >= 3 {
			maHi, maLo := minMax(maList)
			maAvg := avgFloat(maList)
			if maAvg > 0 {
				report.MAConvergence = round2((maHi - maLo) / maAvg * 100.0)
			}
		}

		// 3.1 底部箱体振幅收敛
		boxOK := report.BoxAmplitude > 0 && report.BoxAmplitude <= opts.MaxBoxAmplitude
		if boxOK {
			structureScore += 8
		} else if report.BoxAmplitude <= opts.MaxBoxAmplitude+10 {
			structureScore += 4
		}
		report.Checks = append(report.Checks, AmbushCheckItem{
			Layer:  "第3层·底部形态",
			Name:   fmt.Sprintf("近%d日底部箱体收敛", boxDays),
			Value:  fmt.Sprintf("振幅 %.1f%%（箱体 %.2f ~ %.2f）", report.BoxAmplitude, report.BoxLow, report.BoxHigh),
			Passed: boxOK,
			Tip:    fmt.Sprintf("箱体振幅 ≤ %.0f%% 说明筹码逐步沉淀", opts.MaxBoxAmplitude),
		})

		// 3.2 均线粘合度
		maOK := report.MAConvergence > 0 && report.MAConvergence <= opts.MaxMAConvergence
		if maOK {
			structureScore += 8
		} else if report.MAConvergence <= opts.MaxMAConvergence*1.5 {
			structureScore += 4
		}
		report.Checks = append(report.Checks, AmbushCheckItem{
			Layer:  "第3层·底部形态",
			Name:   "MA5/10/20/60 均线粘合",
			Value:  fmt.Sprintf("离散度 %.2f%%（MA20: %.2f / MA60: %.2f）", report.MAConvergence, report.MA20, report.MA60),
			Passed: maOK,
			Tip:    fmt.Sprintf("离散度 ≤ %.1f%% 视为均线走平粘合，变盘临界点", opts.MaxMAConvergence),
		})

		// 3.3 止跌企稳 & 站稳 MA20
		if report.AboveMA20 {
			structureScore += 5
		}
		if report.RecentNoNewLow {
			structureScore += 4
		}
		stabilizeOK := report.RecentNoNewLow && (!opts.RequireAboveMA20 || report.AboveMA20)
		report.Checks = append(report.Checks, AmbushCheckItem{
			Layer:  "第3层·底部形态",
			Name:   "止跌企稳与 MA20 站稳",
			Value:  fmt.Sprintf("站稳MA20:%s / 近20日止跌:%s", boolCN(report.AboveMA20), boolCN(report.RecentNoNewLow)),
			Passed: stabilizeOK,
			Tip:    "左侧选股，次左侧/站稳20日线后下手，拒绝下跌飞刀",
		})
	} else {
		report.Checks = append(report.Checks, AmbushCheckItem{
			Layer:  "第3层·底部形态",
			Name:   "箱体与均线形态",
			Value:  "历史行情不足",
			Passed: false,
			Tip:    "缺少至少20个交易日历史数据",
		})
	}

	// 历史波动率惩罚/校验
	if report.HV > 0 && report.HV > opts.MaxHV {
		structureScore = math.Max(0, structureScore-3)
	}
	report.StructureScore = round2(clamp(structureScore, 0, 25))

	// =========================================================
	// 第 4 层：主力资金与催化窗口（满分 20 分）
	// =========================================================
	catalystScore := 0.0
	if len(stock.MainMoneyNetInflows) > 0 {
		report.HasMainInflow = true
		n := stock.MainMoneyNetInflows
		report.MainInflow5D = round2(n[:minInt(5, len(n))].SumMainNetIn(ctx))
		report.MainInflow20D = round2(n[:minInt(20, len(n))].SumMainNetIn(ctx))
		report.MainInflow60D = round2(n[:minInt(60, len(n))].SumMainNetIn(ctx))

		// 主力资金由负转正或近20日净流入为正
		prevSegment := 0.0
		if len(n) >= 40 {
			prevSegment = n[20:40].SumMainNetIn(ctx)
		}
		report.InflowTurningPositive = report.MainInflow20D > 0 || (report.MainInflow5D > 0 && report.MainInflow20D > prevSegment)

		inflowOK := report.MainInflow20D > 0 || (!opts.RequirePositiveMainInflow20D && report.InflowTurningPositive)
		if report.MainInflow20D > 0 && report.MainInflow5D > 0 {
			catalystScore += 12
		} else if report.MainInflow20D > 0 {
			catalystScore += 9
		} else if report.InflowTurningPositive {
			catalystScore += 6
		}
		report.Checks = append(report.Checks, AmbushCheckItem{
			Layer:  "第4层·资金催化",
			Name:   "主力资金吸筹迹象",
			Value:  fmt.Sprintf("5日 %.0f万 / 20日 %.0f万 / 60日 %.0f万", report.MainInflow5D, report.MainInflow20D, report.MainInflow60D),
			Passed: inflowOK,
			Tip:    "近20日主力净流入为正或明显边际转暖更佳",
		})
	} else {
		// 资金数据缺失时给中性分，避免一刀切误杀
		catalystScore += 5
		report.Checks = append(report.Checks, AmbushCheckItem{
			Layer:  "第4层·资金催化",
			Name:   "主力资金吸筹迹象",
			Value:  "暂无资金流数据",
			Passed: !opts.RequirePositiveMainInflow20D,
			Tip:    "建议盘后人工核对量价红肥绿瘦与股东户数变化",
		})
	}

	// 4.2 底部近期放量检验（量价红肥绿瘦：低位 + 近期均量/峰值显著放大 + 放量偏阳）
	recentN := opts.RecentVolumeDays
	baseN := opts.BaseVolumeDays
	isAtBottom := report.HasPriceHistory && report.PricePercentile <= opts.MaxPricePercentile && (report.RecentNoNewLow || report.AboveMA20)
	if len(stock.HistoricalKlines) >= recentN+10 {
		klines := stock.HistoricalKlines
		recentSlice := klines[len(klines)-recentN:]
		baseEnd := len(klines) - recentN
		baseStart := baseEnd - baseN
		if baseStart < 0 {
			baseStart = 0
		}
		baseSlice := klines[baseStart:baseEnd]

		recentVolSum := 0.0
		recentTurnSum := 0.0
		peakVol := 0.0
		for _, k := range recentSlice {
			recentVolSum += k.Volume
			recentTurnSum += k.TurnoverRate
			if k.Volume > peakVol {
				peakVol = k.Volume
			}
		}
		baseVolSum := 0.0
		for _, k := range baseSlice {
			baseVolSum += k.Volume
		}
		if len(recentSlice) > 0 && len(baseSlice) > 0 && baseVolSum > 0 {
			recentAvg := recentVolSum / float64(len(recentSlice))
			baseAvg := baseVolSum / float64(len(baseSlice))
			volRatio := recentAvg / baseAvg
			peakRatio := peakVol / baseAvg

			upDays := 0
			downDays := 0
			for _, k := range recentSlice {
				if k.Volume >= baseAvg*1.2 {
					if k.Close >= k.Open || k.PctChg >= 0 {
						upDays++
					} else if k.PctChg < -0.5 {
						downDays++
					}
				}
			}

			report.HasVolumeData = true
			report.RecentAvgVolume = round2(recentAvg)
			report.BaseAvgVolume = round2(baseAvg)
			report.VolumeRatio = round2(volRatio)
			report.PeakVolumeRatio = round2(peakRatio)
			report.UpVolumeDays = upDays
			report.DownVolumeDays = downDays
			report.AvgTurnoverRate = round2(recentTurnSum / float64(len(recentSlice)))

			volExpanded := (volRatio >= opts.MinVolumeRatio || peakRatio >= opts.MinPeakVolumeRatio) && volRatio >= opts.MinVolumeRatio*0.85
			bullishVol := upDays >= 1 && upDays >= downDays
			report.BottomVolumeMatched = isAtBottom && volExpanded && bullishVol

			switch {
			case report.BottomVolumeMatched:
				report.VolumeSignal = fmt.Sprintf("底部放量启动 %.2fx（%d阳%d阴）", report.VolumeRatio, upDays, downDays)
				catalystScore += 6
			case volExpanded && !bullishVol:
				report.VolumeSignal = fmt.Sprintf("放量偏阴谨防派发 %.2fx（%d阳%d阴）", report.VolumeRatio, upDays, downDays)
				catalystScore = math.Max(0, catalystScore-3)
			case volExpanded && !isAtBottom:
				report.VolumeSignal = fmt.Sprintf("非低位放量 %.2fx（分位%.0f%%）", report.VolumeRatio, report.PricePercentile)
			case volRatio >= 1.15 && isAtBottom:
				report.VolumeSignal = fmt.Sprintf("底部温和增量 %.2fx", report.VolumeRatio)
				catalystScore += 2
			default:
				report.VolumeSignal = fmt.Sprintf("底部缩量蓄势 %.2fx", report.VolumeRatio)
			}

			report.Checks = append(report.Checks, AmbushCheckItem{
				Layer:  "第4层·资金催化",
				Name:   "底部近期放量信号",
				Value:  fmt.Sprintf("近%d日量比 %.2fx / 峰值 %.2fx / 放量收阳 %d天 / 均换手 %.2f%%", recentN, report.VolumeRatio, report.PeakVolumeRatio, upDays, report.AvgTurnoverRate),
				Passed: report.BottomVolumeMatched || (!opts.RequireBottomVolume && volRatio >= 1.15 && bullishVol),
				Tip:    fmt.Sprintf("底部低位(分位≤%.0f%%) + 近%d日均量/前%d日均量 ≥ %.2fx 且放量偏阳，识别资金进场启动", opts.MaxPricePercentile, recentN, baseN, opts.MinVolumeRatio),
			})
		}
	} else {
		report.VolumeSignal = "暂缺日K成交量数据"
		report.Checks = append(report.Checks, AmbushCheckItem{
			Layer:  "第4层·资金催化",
			Name:   "底部近期放量信号",
			Value:  "暂无日K量能数据",
			Passed: !opts.RequireBottomVolume,
			Tip:    "需至少25个交易日K线成交量以校验底部放量启动信号",
		})
	}

	// 4.3 财报窗口 & 机构关注度
	hasCatalystMeta := appointDate != "--" || (report.OrgRating != "" && report.OrgRating != "--")
	if appointDate != "--" {
		catalystScore += 4
	}
	if report.OrgRating != "" && report.OrgRating != "--" {
		catalystScore += 4
	}
	report.Checks = append(report.Checks, AmbushCheckItem{
		Layer:  "第4层·资金催化",
		Name:   "财报窗口与机构关注",
		Value:  fmt.Sprintf("预约财报日: %s", appointDate),
		Passed: hasCatalystMeta,
		Tip:    "结合政策/涨价/展会催化日历确认30~60天内驱动事件",
	})
	report.CatalystFlowScore = round2(clamp(catalystScore, 0, 20))

	// =========================================================
	// 综合评分、评级、参考交易价位
	// =========================================================
	report.TotalScore = round2(report.SafetyScore + report.ValuationScore + report.StructureScore + report.CatalystFlowScore)
	if report.Vetoed {
		report.Grade = "规避"
		report.PoolType = "规避"
	} else {
		switch {
		case report.TotalScore >= 82:
			report.Grade = "S"
		case report.TotalScore >= 72:
			report.Grade = "A"
		case report.TotalScore >= 60:
			report.Grade = "B"
		default:
			report.Grade = "C"
		}

		// 自动建议所属子池
		if report.BottomVolumeMatched && (opts.StrategyMode == "bottom_volume" || opts.RequireBottomVolume || report.VolumeRatio >= opts.MinVolumeRatio) {
			report.PoolType = "C池·底部放量"
		} else if report.ROE >= 8 && (report.PriceSpace >= 10 || report.ValueTotalScore == "优秀" || report.ValueTotalScore == "良好") {
			report.PoolType = "A池·景气反转"
		} else if report.MarketCapYi >= 50 && report.MarketCapYi <= 350 && report.TotalScore >= 60 {
			report.PoolType = "B池·事件/高低切"
		} else {
			report.PoolType = "观察备选"
		}
	}

	// 交易参考位（箱体止损位、右侧突破位、第一止盈目标与盈亏比）
	if price > 0 {
		stopLoss := price * 0.92
		if report.BoxLow > 0 && report.BoxLow < price {
			boxStop := report.BoxLow * 0.97
			// 若箱体下沿距现价过远(>15%)，采用更紧凑的风控止损参考
			if (price-boxStop)/price <= 0.15 {
				stopLoss = boxStop
			}
		}
		report.SuggestedStopLoss = round2(stopLoss)

		breakout := price * 1.05
		if report.BoxHigh > price {
			breakout = report.BoxHigh * 1.01
		}
		report.SuggestedBreakout = round2(breakout)

		target1 := price * 1.18
		if report.RightPrice > price*1.12 && report.RightPrice < price*2.0 {
			target1 = report.RightPrice
		}
		report.SuggestedTarget1 = round2(target1)

		risk := price - report.SuggestedStopLoss
		reward := report.SuggestedTarget1 - price
		if risk > 0 && reward > 0 {
			report.RiskRewardRatio = round2(reward / risk)
		}
	}

	report.Summary = buildAmbushSummary(report)
	return report
}

func buildAmbushSummary(r AmbushReport) string {
	if r.Vetoed {
		return "触发排雷一票否决（" + strings.Join(r.VetoReasons, "；") + "），建议直接剔除。"
	}
	parts := []string{}
	if r.HasPriceHistory {
		if r.PricePercentile <= 25 {
			parts = append(parts, fmt.Sprintf("历史价格分位仅%.1f%%处于低位区间", r.PricePercentile))
		} else if r.PricePercentile <= 40 {
			parts = append(parts, fmt.Sprintf("历史价格分位%.1f%%偏低", r.PricePercentile))
		} else {
			parts = append(parts, fmt.Sprintf("当前位置分位%.1f%%偏高需防追高", r.PricePercentile))
		}
		if r.MAConvergence > 0 && r.MAConvergence <= 8 {
			parts = append(parts, "均线粘合度良好")
		}
		if r.AboveMA20 && r.RecentNoNewLow {
			parts = append(parts, "已站稳20日线呈止跌企稳态")
		}
	}
	if r.BottomVolumeMatched {
		parts = append(parts, fmt.Sprintf("底部近期放量明显（量比%.2fx，%d阳%d阴）呈现资金试盘启动迹象", r.VolumeRatio, r.UpVolumeDays, r.DownVolumeDays))
	} else if r.HasVolumeData && r.VolumeRatio >= 1.5 && r.DownVolumeDays > r.UpVolumeDays {
		parts = append(parts, fmt.Sprintf("近期虽放量(%.2fx)但阴线偏多，谨防弱势派发", r.VolumeRatio))
	}
	if r.HasMainInflow && r.MainInflow20D > 0 {
		parts = append(parts, fmt.Sprintf("近20日主力净流入%.0f万", r.MainInflow20D))
	}
	if r.RiskRewardRatio >= 2.0 {
		parts = append(parts, fmt.Sprintf("参考盈亏比%.2f:1具备赔率优势", r.RiskRewardRatio))
	}
	if len(parts) == 0 {
		return "建议结合行业催化日历与日线量价红肥绿瘦形态进一步确认。"
	}
	return strings.Join(parts, "，") + "。"
}

// AmbushScreenResult 批量筛选结果汇总
type AmbushScreenResult struct {
	TotalScanned int            `json:"total_scanned"`
	Evaluated    int            `json:"evaluated"`
	Matched      int            `json:"matched"`
	VetoedCount  int            `json:"vetoed_count"`
	Reports      []AmbushReport `json:"reports"`
}

// ScreenAmbushStocks 按东方财富初筛条件 + 四层埋伏分析器并发筛选股票
func ScreenAmbushStocks(ctx context.Context, filter eastmoney.Filter, opts AmbushOptions) (AmbushScreenResult, error) {
	opts.Normalize()
	res := AmbushScreenResult{
		Reports: []AmbushReport{},
	}

	candidates, err := datacenter.EastMoney.QuerySelectedStocksWithFilter(ctx, filter)
	if err != nil {
		return res, err
	}
	res.TotalScanned = len(candidates)
	if len(candidates) == 0 {
		return res, nil
	}

	// 预过滤 ST、市值上限并按低 PE / 高 ROE 排序以优先分析最匹配的低位标的
	filtered := make(eastmoney.StockInfoList, 0, len(candidates))
	for _, s := range candidates {
		if opts.ExcludeST && (strings.Contains(strings.ToUpper(s.SecurityNameAbbr), "ST") || strings.Contains(s.SecurityNameAbbr, "退")) {
			continue
		}
		capYi := s.TotalMarketCap / 1e8
		if opts.MinMarketCap > 0 && capYi < opts.MinMarketCap {
			continue
		}
		if opts.MaxMarketCap > 0 && capYi > opts.MaxMarketCap {
			continue
		}
		filtered = append(filtered, s)
	}
	sort.Slice(filtered, func(i, j int) bool {
		// 优先低 PB + 正 PE + 高 ROE
		scoreI := filtered[i].RoeWeight - filtered[i].PBNewMRQ*2.0
		scoreJ := filtered[j].RoeWeight - filtered[j].PBNewMRQ*2.0
		return scoreI > scoreJ
	})

	if len(filtered) > opts.MaxCandidates {
		filtered = filtered[:opts.MaxCandidates]
	}
	res.Evaluated = len(filtered)

	chanSize := int(viper.GetFloat64("app.chan_size"))
	if chanSize <= 0 {
		chanSize = 4
	}
	if chanSize > 8 {
		chanSize = 8
	}
	workerCount := minInt(len(filtered), chanSize)
	if workerCount < 1 {
		workerCount = 1
	}

	analyzer := NewAmbushAnalyzer(opts)
	jobChan := make(chan struct{}, workerCount)
	var wg sync.WaitGroup
	var mu sync.Mutex

	for _, baseInfo := range filtered {
		wg.Add(1)
		jobChan <- struct{}{}
		go func(info eastmoney.StockInfo) {
			defer func() {
				wg.Done()
				<-jobChan
				if r := recover(); r != nil {
					logging.Errorf(ctx, "ScreenAmbushStocks recover from:%v", r)
				}
			}()

			stock, err := models.NewStock(ctx, info)
			if err != nil {
				logging.Errorf(ctx, "ScreenAmbushStocks NewStock %s err:%v", info.Secucode, err)
				return
			}
			report := analyzer.Analyze(ctx, stock)

			mu.Lock()
			defer mu.Unlock()
			if report.Vetoed {
				res.VetoedCount++
				if opts.FilterVetoed {
					return
				}
			}
			if report.TotalScore < opts.MinScore {
				return
			}
			if opts.RequireAboveMA20 && report.HasPriceHistory && !report.AboveMA20 {
				return
			}
			if opts.RequirePositiveMainInflow20D && report.HasMainInflow && report.MainInflow20D <= 0 {
				return
			}
			if (opts.RequireBottomVolume || opts.StrategyMode == "bottom_volume") && !report.BottomVolumeMatched {
				return
			}
			res.Reports = append(res.Reports, report)
		}(baseInfo)
	}
	wg.Wait()

	sort.Slice(res.Reports, func(i, j int) bool {
		if res.Reports[i].Vetoed != res.Reports[j].Vetoed {
			return !res.Reports[i].Vetoed
		}
		if opts.StrategyMode == "bottom_volume" && res.Reports[i].BottomVolumeMatched != res.Reports[j].BottomVolumeMatched {
			return res.Reports[i].BottomVolumeMatched
		}
		if res.Reports[i].TotalScore != res.Reports[j].TotalScore {
			return res.Reports[i].TotalScore > res.Reports[j].TotalScore
		}
		if opts.StrategyMode == "bottom_volume" && res.Reports[i].VolumeRatio != res.Reports[j].VolumeRatio {
			return res.Reports[i].VolumeRatio > res.Reports[j].VolumeRatio
		}
		return res.Reports[i].PricePercentile < res.Reports[j].PricePercentile
	})
	res.Matched = len(res.Reports)
	return res, nil
}

func extractValidPrices(prices []float64) []float64 {
	out := make([]float64, 0, len(prices))
	for _, p := range prices {
		if !math.IsNaN(p) && !math.IsInf(p, 0) && p > 0 {
			out = append(out, p)
		}
	}
	return out
}

func minMax(vals []float64) (maxVal, minVal float64) {
	if len(vals) == 0 {
		return 0, 0
	}
	maxVal, minVal = vals[0], vals[0]
	for _, v := range vals[1:] {
		if v > maxVal {
			maxVal = v
		}
		if v < minVal {
			minVal = v
		}
	}
	return maxVal, minVal
}

func movingAverage(prices []float64, period int) float64 {
	if len(prices) < period || period <= 0 {
		return 0
	}
	sum := 0.0
	for _, v := range prices[len(prices)-period:] {
		sum += v
	}
	return sum / float64(period)
}

func avgFloat(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	sum := 0.0
	for _, v := range vals {
		sum += v
	}
	return sum / float64(len(vals))
}

func sanitizeFloat(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

func round2(v float64) float64 {
	return math.Round(sanitizeFloat(v)*100) / 100
}

func clamp(v, minV, maxV float64) float64 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func boolCN(b bool) string {
	if b {
		return "是"
	}
	return "否"
}

func nonEmpty(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}
