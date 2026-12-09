// 获取东方财富个股历史日K线（含成交量、成交额、换手率、涨跌幅）

package eastmoney

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/axiaoxin-com/logging"
)

// Kline 单日K线数据（前复权）
type Kline struct {
	Date         string  `json:"date"`
	Open         float64 `json:"open"`
	Close        float64 `json:"close"`
	High         float64 `json:"high"`
	Low          float64 `json:"low"`
	Volume       float64 `json:"volume"`        // 成交量（手）
	Amount       float64 `json:"amount"`        // 成交额（元）
	Amplitude    float64 `json:"amplitude"`     // 振幅（%）
	PctChg       float64 `json:"pct_chg"`       // 涨跌幅（%）
	Chg          float64 `json:"chg"`           // 涨跌额（元）
	TurnoverRate float64 `json:"turnover_rate"` // 换手率（%）
}

// KlineList 历史K线列表（按日期升序，最新交易日在末尾）
type KlineList []Kline

type respDailyKline struct {
	Data *struct {
		Code   string   `json:"code"`
		Name   string   `json:"name"`
		Klines []string `json:"klines"`
	} `json:"data"`
}

// BuildEastMoneySecID 将 601117.SH / 300760.SZ / 601117 转换为东方财富 secid（沪市=1，深/北=0）
func BuildEastMoneySecID(secuCode string) string {
	raw := strings.ToUpper(strings.TrimSpace(secuCode))
	if raw == "" {
		return ""
	}
	code := raw
	market := ""
	if parts := strings.Split(raw, "."); len(parts) == 2 {
		code = parts[0]
		market = parts[1]
	}
	if market == "SH" || (market == "" && strings.HasPrefix(code, "6")) {
		return "1." + code
	}
	return "0." + code
}

// ParseKlineStrings 解析东方财富 kline 逗号分隔字符串列表
// 格式: "日期,开盘,收盘,最高,最低,成交量,成交额,振幅,涨跌幅,涨跌额,换手率"
func ParseKlineStrings(raw []string) KlineList {
	list := make(KlineList, 0, len(raw))
	for _, line := range raw {
		fields := strings.Split(strings.TrimSpace(line), ",")
		if len(fields) < 11 {
			continue
		}
		openP, _ := strconv.ParseFloat(fields[1], 64)
		closeP, _ := strconv.ParseFloat(fields[2], 64)
		highP, _ := strconv.ParseFloat(fields[3], 64)
		lowP, _ := strconv.ParseFloat(fields[4], 64)
		vol, _ := strconv.ParseFloat(fields[5], 64)
		amt, _ := strconv.ParseFloat(fields[6], 64)
		amp, _ := strconv.ParseFloat(fields[7], 64)
		pct, _ := strconv.ParseFloat(fields[8], 64)
		chg, _ := strconv.ParseFloat(fields[9], 64)
		turn, _ := strconv.ParseFloat(fields[10], 64)
		if closeP <= 0 {
			continue
		}
		list = append(list, Kline{
			Date:         fields[0],
			Open:         openP,
			Close:        closeP,
			High:         highP,
			Low:          lowP,
			Volume:       vol,
			Amount:       amt,
			Amplitude:    amp,
			PctChg:       pct,
			Chg:          chg,
			TurnoverRate: turn,
		})
	}
	return list
}

// QueryDailyKlines 查询个股最近 limit 个交易日的前复权日K线（含成交量与换手率）
func (e EastMoney) QueryDailyKlines(ctx context.Context, secuCode string, limit int) (KlineList, error) {
	secID := BuildEastMoneySecID(secuCode)
	if secID == "" {
		return nil, fmt.Errorf("invalid secucode: %s", secuCode)
	}
	if limit <= 0 {
		limit = 120
	}
	apiURL := fmt.Sprintf(
		"https://push2his.eastmoney.com/api/qt/stock/kline/get?secid=%s&fields1=f1,f2,f3,f4,f5,f6&fields2=f51,f52,f53,f54,f55,f56,f57,f58,f59,f60,f61&klt=101&fqt=1&end=20500101&lmt=%d",
		secID, limit,
	)

	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	req.Header.Set("Referer", "https://quote.eastmoney.com/")

	client := e.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		logging.Debugf(ctx, "QueryDailyKlines %s error: %v", secuCode, err)
		return nil, err
	}
	defer resp.Body.Close()

	var parsed respDailyKline
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, err
	}
	if parsed.Data == nil || len(parsed.Data.Klines) == 0 {
		return nil, fmt.Errorf("empty klines for %s", secuCode)
	}
	return ParseKlineStrings(parsed.Data.Klines), nil
}
