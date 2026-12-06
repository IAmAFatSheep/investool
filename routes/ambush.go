// 低位埋伏工作台与接口路由

package routes

import (
	"net/http"
	"sort"

	"github.com/axiaoxin-com/goutils"
	"github.com/axiaoxin-com/investool/core"
	"github.com/axiaoxin-com/investool/datacenter/eastmoney"
	"github.com/axiaoxin-com/investool/models"
	"github.com/axiaoxin-com/investool/version"
	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"
)

// AmbushIndex 低位埋伏策略工作台页面
func AmbushIndex(c *gin.Context) {
	store := core.NewAmbushStateStore(viper.GetString("desktop.data_dir"))
	data := gin.H{
		"Env":            viper.GetString("env"),
		"Version":        version.Version,
		"PageTitle":      "低位埋伏工作台",
		"Error":          "",
		"IndustryList":   models.StockIndustryList,
		"DefaultOptions": core.DefaultAmbushOptions,
		"IsDesktop":      viper.GetBool("desktop.mode") || c.Query("desktop") == "1",
		"DataFilePath":   store.FilePath(),
	}
	c.HTML(http.StatusOK, "ambush_index.html", data)
}

// AmbushGetState 读取本地磁盘持久化的低位埋伏工作台状态
func AmbushGetState(c *gin.Context) {
	store := core.NewAmbushStateStore(viper.GetString("desktop.data_dir"))
	st, exists, err := store.Load()
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"Error":    err.Error(),
			"Exists":   exists,
			"FilePath": store.FilePath(),
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"Error":    "",
		"Exists":   exists,
		"State":    st,
		"FilePath": store.FilePath(),
	})
}

// AmbushSaveState 将低位埋伏工作台状态持久化到本地磁盘
func AmbushSaveState(c *gin.Context) {
	store := core.NewAmbushStateStore(viper.GetString("desktop.data_dir"))
	var st core.AmbushState
	if err := c.ShouldBindJSON(&st); err != nil {
		c.JSON(http.StatusOK, gin.H{
			"Error":    err.Error(),
			"FilePath": store.FilePath(),
		})
		return
	}
	if err := store.Save(&st); err != nil {
		c.JSON(http.StatusOK, gin.H{
			"Error":    err.Error(),
			"FilePath": store.FilePath(),
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"Error":    "",
		"Saved":    true,
		"FilePath": store.FilePath(),
	})
}

// AmbushDailyGet 获取今日低位埋伏策略、定时配置与历史日期列表
func AmbushDailyGet(c *gin.Context) {
	mgr := core.GetDailyStrategyManager(viper.GetString("desktop.data_dir"))
	c.JSON(http.StatusOK, gin.H{
		"Error":        "",
		"Snapshot":     mgr.GetLatest(),
		"Config":       mgr.GetConfig(),
		"NextRun":      mgr.NextRunDescription(),
		"HistoryDates": mgr.ListHistoryDates(),
		"Refreshing":   mgr.IsRefreshing(),
	})
}

// AmbushDailyRefresh 立即手动触发今日策略更新
func AmbushDailyRefresh(c *gin.Context) {
	mgr := core.GetDailyStrategyManager(viper.GetString("desktop.data_dir"))
	snap := mgr.RefreshDailyStrategy(c.Request.Context(), "manual")
	c.JSON(http.StatusOK, gin.H{
		"Error":        "",
		"Snapshot":     snap,
		"Config":       mgr.GetConfig(),
		"NextRun":      mgr.NextRunDescription(),
		"HistoryDates": mgr.ListHistoryDates(),
		"Refreshing":   false,
	})
}

// AmbushDailyUpdateConfig 更新每日自动更新定时配置与跟踪股票编号列表
func AmbushDailyUpdateConfig(c *gin.Context) {
	mgr := core.GetDailyStrategyManager(viper.GetString("desktop.data_dir"))
	var cfg core.DailyScheduleConfig
	if err := c.ShouldBindJSON(&cfg); err != nil {
		c.JSON(http.StatusOK, gin.H{
			"Error": err.Error(),
		})
		return
	}
	saved, err := mgr.UpdateConfig(cfg)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"Error": err.Error(),
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"Error":   "",
		"Config":  saved,
		"NextRun": mgr.NextRunDescription(),
	})
}

// AmbushDailyHistory 按日期回溯已归档的每日策略快照
func AmbushDailyHistory(c *gin.Context) {
	mgr := core.GetDailyStrategyManager(viper.GetString("desktop.data_dir"))
	dateStr := c.Query("date")
	snap, err := mgr.LoadHistoryByDate(dateStr)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"Error": "未找到该日期的历史策略记录: " + err.Error(),
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"Error":    "",
		"Snapshot": snap,
	})
}

// ParamAmbushDiagnose 个股埋伏诊断请求参数
type ParamAmbushDiagnose struct {
	Keyword       string             `json:"keyword" form:"ambush_keyword"`
	AmbushOptions core.AmbushOptions `json:"options"`
}

// AmbushDiagnose 个股低位埋伏四层漏斗诊断接口
func AmbushDiagnose(c *gin.Context) {
	data := gin.H{
		"Env":       viper.GetString("env"),
		"Version":   version.Version,
		"PageTitle": "低位埋伏诊断结果",
		"Error":     "",
		"Reports":   []core.AmbushReport{},
	}

	param := ParamAmbushDiagnose{}
	if err := c.ShouldBind(&param); err != nil {
		data["Error"] = err.Error()
		c.JSON(http.StatusOK, data)
		return
	}
	if param.Keyword == "" {
		data["Error"] = "请填写股票代码或简称"
		c.JSON(http.StatusOK, data)
		return
	}
	keywords := goutils.SplitStringFields(param.Keyword)
	if len(keywords) == 0 {
		data["Error"] = "请填写股票代码或简称"
		c.JSON(http.StatusOK, data)
		return
	}
	if len(keywords) > 20 {
		data["Error"] = "单次埋伏诊断最多支持 20 只股票"
		c.JSON(http.StatusOK, data)
		return
	}

	searcher := core.NewSearcher(c)
	stocks, err := searcher.SearchStocks(c, keywords)
	if err != nil {
		data["Error"] = err.Error()
		c.JSON(http.StatusOK, data)
		return
	}

	analyzer := core.NewAmbushAnalyzer(param.AmbushOptions)
	reports := make([]core.AmbushReport, 0, len(stocks))
	for _, stock := range stocks {
		reports = append(reports, analyzer.Analyze(c, stock))
	}
	sort.Slice(reports, func(i, j int) bool {
		if reports[i].Vetoed != reports[j].Vetoed {
			return !reports[i].Vetoed
		}
		return reports[i].TotalScore > reports[j].TotalScore
	})

	data["Reports"] = reports
	c.JSON(http.StatusOK, data)
}

// ParamAmbushScreen 批量低位埋伏选股请求参数
type ParamAmbushScreen struct {
	Filter        eastmoney.Filter   `json:"filter"`
	AmbushOptions core.AmbushOptions `json:"options"`
}

// AmbushScreen 批量低位埋伏选股接口
func AmbushScreen(c *gin.Context) {
	data := gin.H{
		"Env":       viper.GetString("env"),
		"Version":   version.Version,
		"PageTitle": "低位埋伏批量选股结果",
		"Error":     "",
	}

	param := ParamAmbushScreen{}
	if err := c.ShouldBind(&param); err != nil {
		data["Error"] = err.Error()
		c.JSON(http.StatusOK, data)
		return
	}

	result, err := core.ScreenAmbushStocks(c, param.Filter, param.AmbushOptions)
	if err != nil {
		data["Error"] = err.Error()
		c.JSON(http.StatusOK, data)
		return
	}

	data["Result"] = result
	c.JSON(http.StatusOK, data)
}
