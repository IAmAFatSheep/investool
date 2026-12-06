package routes

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/axiaoxin-com/investool/services"
	"github.com/axiaoxin-com/investool/webserver"
	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
)

func setupAmbushTestEngine() *gin.Engine {
	gin.SetMode(gin.TestMode)
	viper.Set("server.mode", "test")
	viper.Set("statics.tmpl_path", "html/*")
	viper.Set("statics.url", "/statics")
	viper.Set("basic_auth.username", "admin")
	viper.Set("basic_auth.password", "admin")
	viper.Set("env", "localhost")
	services.Init()

	engine := webserver.NewGinEngine()
	Register(engine)
	return engine
}

func TestAmbushIndexPage(t *testing.T) {
	defer viper.Reset()
	r := setupAmbushTestEngine()

	req := httptest.NewRequest(http.MethodGet, "/ambush", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	body := w.Body.String()
	assert.Contains(t, body, "A股低位埋伏策略工作台")
	assert.Contains(t, body, "市场环境与总仓位开关")
	assert.Contains(t, body, "3-4-3仓位与风控")
	assert.Contains(t, body, "埋伏池")
	assert.Contains(t, body, "/statics/js/ambush.js")
}

func TestAmbushStaticJSServed(t *testing.T) {
	defer viper.Reset()
	r := setupAmbushTestEngine()

	req := httptest.NewRequest(http.MethodGet, "/statics/js/ambush.js", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "investool_ambush_watchlist_v1")
}

func TestAmbushDiagnoseValidation(t *testing.T) {
	defer viper.Reset()
	r := setupAmbushTestEngine()

	// 空关键词校验
	form := url.Values{}
	form.Set("ambush_keyword", "")
	req := httptest.NewRequest(http.MethodPost, "/ambush/diagnose", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	var resp map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	assert.NoError(t, err)
	assert.Equal(t, "请填写股票代码或简称", resp["Error"])

	// 超过 20 只股票校验
	many := make([]string, 21)
	for i := range many {
		many[i] = "600519"
	}
	form2 := url.Values{}
	form2.Set("ambush_keyword", strings.Join(many, "/"))
	req2 := httptest.NewRequest(http.MethodPost, "/ambush/diagnose", strings.NewReader(form2.Encode()))
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)

	assert.Equal(t, http.StatusOK, w2.Code)
	var resp2 map[string]interface{}
	err = json.Unmarshal(w2.Body.Bytes(), &resp2)
	assert.NoError(t, err)
	assert.Contains(t, resp2["Error"], "20")
}

func TestAmbushParamFormBinding(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	var gotDiag ParamAmbushDiagnose
	var gotScreen ParamAmbushScreen
	r.POST("/bind_diag", func(c *gin.Context) {
		assert.NoError(t, c.ShouldBind(&gotDiag))
		c.Status(http.StatusOK)
	})
	r.POST("/bind_screen", func(c *gin.Context) {
		assert.NoError(t, c.ShouldBind(&gotScreen))
		c.Status(http.StatusOK)
	})

	diagForm := url.Values{}
	diagForm.Set("ambush_keyword", "600519")
	diagForm.Set("ambush_lookback_days", "750")
	diagForm.Set("ambush_max_price_percentile", "28")
	diagForm.Set("ambush_strict_audit", "true")
	diagForm.Set("ambush_require_above_ma20", "true")
	req := httptest.NewRequest(http.MethodPost, "/bind_diag", strings.NewReader(diagForm.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "600519", gotDiag.Keyword)
	assert.Equal(t, 750, gotDiag.AmbushOptions.LookbackDays)
	assert.Equal(t, 28.0, gotDiag.AmbushOptions.MaxPricePercentile)
	assert.True(t, gotDiag.AmbushOptions.StrictAudit)
	assert.True(t, gotDiag.AmbushOptions.RequireAboveMA20)

	screenForm := url.Values{}
	screenForm.Set("selector_min_roe", "8")
	screenForm.Set("selector_exclude_kcb", "true")
	screenForm.Set("ambush_strategy_mode", "rotation")
	screenForm.Set("ambush_max_market_cap", "300")
	screenForm.Set("ambush_min_score", "65")
	req2 := httptest.NewRequest(http.MethodPost, "/bind_screen", strings.NewReader(screenForm.Encode()))
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	assert.Equal(t, http.StatusOK, w2.Code)
	assert.Equal(t, 8.0, gotScreen.Filter.MinROE)
	assert.True(t, gotScreen.Filter.ExcludeKCB)
	assert.Equal(t, "rotation", gotScreen.AmbushOptions.StrategyMode)
	assert.Equal(t, 300.0, gotScreen.AmbushOptions.MaxMarketCap)
	assert.Equal(t, 65.0, gotScreen.AmbushOptions.MinScore)
}
