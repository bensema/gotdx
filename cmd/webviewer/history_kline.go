package main

import (
	"strconv"
	"strings"
	"time"

	"github.com/bensema/gotdx/proto"
	"github.com/bensema/gotdx/types"
)

func historyKLineParams(extended bool) []methodParam {
	market, code, help := "0", "000001", "0=深圳 1=上海 2=北京"
	if extended {
		market, code, help = "31", "00700", "31=香港主板 74=美股"
	}
	return []methodParam{
		{Key: "market", Label: "市场", Type: "number", Default: market, Help: help},
		{Key: "code", Label: "代码", Type: "text", Default: code},
		{Key: "period", Label: "周期", Type: "number", Default: "0", Help: "0=5 分钟 4=日线 7 或 8=1 分钟"},
		{Key: "start_date", Label: "开始日期", Type: "number", Placeholder: "YYYYMMDD", Help: "含当日，留空按工作日回溯"},
		{Key: "end_date", Label: "结束日期", Type: "number", Placeholder: "YYYYMMDD", Help: "含当日，留空取今天"},
		{Key: "days", Label: "回溯工作日数", Type: "number", Placeholder: "自动估算", Help: "与开始日期二选一，最多取单次上限对应的工作日数"},
	}
}

func runHistoryKLine(def methodDef, params map[string]string) (queryPayload, map[string]any, error) {
	extended := def.Target == "ex"
	defaultMarket, defaultCode := types.MarketSZ.Uint8(), "000001"
	newClient := newMainClient
	if extended {
		defaultMarket, defaultCode = types.ExCategoryHKMainBoard, "00700"
		newClient = newExClient
	}
	market, err := parseUint8Value(params, "market", defaultMarket)
	if err != nil {
		return queryPayload{}, nil, err
	}
	code := strings.TrimSpace(valueOrDefault(params, "code", defaultCode))
	period, err := parseUint16Value(params, "period", types.KLINE_TYPE_5MIN)
	if err != nil {
		return queryPayload{}, nil, err
	}
	start, err := parseUint32Value(params, "start_date", 0)
	if err != nil {
		return queryPayload{}, nil, err
	}
	end, err := parseUint32Value(params, "end_date", 0)
	if err != nil {
		return queryPayload{}, nil, err
	}
	days, err := parseUint32Value(params, "days", 0)
	if err != nil {
		return queryPayload{}, nil, err
	}

	// 高层方法会在连接前校验日期区间，并按市场和周期推算缺省起始日。
	client := newClient()
	defer client.Disconnect()
	query := client.StockHistoryKLine
	switch def.Key {
	case "goods_history_kline":
		query = client.GoodsHistoryKLine
	case "ex_history_kline":
		query = client.ExHistoryKLine
	}
	bars, err := query(market, code, period, start, end, int(days))
	if err != nil {
		return queryPayload{}, nil, err
	}
	request := map[string]any{"market": market, "code": code, "period": period, "start_date": start, "end_date": end, "days": days}
	return historyKLinePayload(bars, extended, period), request, nil
}

func historyKLinePayload(bars []proto.HistoryKLineBar, extended bool, period uint16) queryPayload {
	key, layout := "datetime", time.DateTime
	if period == types.KLINE_TYPE_DAILY {
		key, layout = "date", time.DateOnly
	}
	columns := []string{key, "open", "high", "low", "close", "vol", "amount"}
	splitTradingDay := extended && period != types.KLINE_TYPE_DAILY
	if splitTradingDay {
		columns = append([]string{"date", "time"}, columns[1:]...)
	}
	hasCounts := false
	if extended {
		columns = append(columns, "settle")
	} else {
		for _, bar := range bars {
			if bar.UpCount != 0 || bar.DownCount != 0 {
				hasCounts = true
				columns = append(columns, "up_count", "down_count")
				break
			}
		}
	}
	columns = append(columns, "date_num")
	// 协议价格为 float32，按原始精度显示，保留外汇等小数位较多的报价。
	price := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 32) }
	rows := make([][]string, 0, len(bars))
	for _, bar := range bars {
		row := []string{formatTradingTime(bar.DateTime, layout), price(bar.Open), price(bar.High),
			price(bar.Low), price(bar.Close), formatAny(bar.Vol), formatFloat(bar.Amount)}
		if splitTradingDay {
			row = append([]string{formatTradingTime(bar.DateTime, time.DateOnly), formatTradingTime(bar.DateTime, time.TimeOnly)}, row[1:]...)
		}
		if extended {
			row = append(row, price(bar.Settle))
		} else if hasCounts {
			row = append(row, formatAny(bar.UpCount), formatAny(bar.DownCount))
		}
		rows = append(rows, append(row, formatAny(bar.DateNum)))
	}
	result := queryPayload{columns: columns, rows: rows, raw: bars}
	if (extended && len(rows) == 1500) || (!extended && len(rows) == 1000) {
		result.warning = "已达到单次返回上限，日期区间可能未覆盖完整。请缩短查询区间。"
	}
	return result
}
