package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// 只转换明确按 HHMMSS 编码的字段，不能把逐笔的午夜 00:00 当成缺失。
func packedClock(value uint32) string {
	if value == 0 || value > 235959 || value/100%100 > 59 || value%100 > 59 {
		return ""
	}
	return fmt.Sprintf("%02d:%02d:%02d", value/10000, value/100%100, value%100)
}

// 日及更长周期的原始时间可能是 00:00 或 15:00，不能当成实际成交时刻。
func displayBarDates(method string, request map[string]any, result *queryPayload) {
	key := "period"
	switch method {
	case "stock_kline", "stock_kline_offset":
		key = "category"
	case "ex_kline", "ex_kline2", "mac_symbol_bars", "mac_ex_symbol_bars", "goods_kline":
	default:
		return
	}
	period, ok := request[key].(uint16)
	if !ok || len(result.columns) == 0 || result.columns[0] != "datetime" {
		return
	}
	switch period {
	case 4, 5, 6, 9, 10, 11:
		result.columns[0] = "date"
		for _, row := range result.rows {
			if len(row) > 0 && len(row[0]) >= len(time.DateOnly) {
				row[0] = row[0][:len(time.DateOnly)]
			}
		}
	}
}

// 动态表只根据已知列名转换，证券代码和不透明的数字列保持原值。
func displayICFQSTime(column string, value any) string {
	s := formatAny(value)
	switch strings.ToLower(column) {
	case "rq", "date", "datadate", "trade_date", "tradedate", "time", "server_update_time", "server_update_date":
		if n, ok := value.(float64); ok && n == float64(int64(n)) {
			s = strconv.FormatInt(int64(n), 10)
		}
	default:
		return s
	}
	if strings.EqualFold(column, "rq") && strings.HasSuffix(s, " 00:00:00") {
		return validTradingDay(strings.TrimSuffix(s, " 00:00:00"))
	}
	n, err := strconv.ParseUint(s, 10, 32)
	if err != nil {
		return s
	}
	switch strings.ToLower(column) {
	case "time", "server_update_time":
		if len(s) <= 6 {
			return packedClock(uint32(n))
		}
	default:
		if len(s) == 8 || n == 0 {
			return formatQueryDay(uint32(n))
		}
	}
	return s
}

// 题材 K 线第一个结果集的 N001 是日期，其他题材接口的同名列含义不同。
func topicKLinePayload(raw map[string]any, tableIndex int) queryPayload {
	payload := payloadFromICFQSTable(raw, tableIndex)
	if tableIndex == 0 && len(payload.columns) != 0 && payload.columns[0] == "N001" {
		for _, row := range payload.rows {
			row[0] = displayICFQSTime("date", row[0])
		}
	}
	return payload
}

// 查询日为零表示最新交易日，仅带可选日期的接口支持这一约定。
func parseTradingDate(params map[string]string, key string, def uint32) (uint32, error) {
	date, err := parseUint32Value(params, key, def)
	if err != nil {
		return 0, err
	}
	if date == 0 && def == 0 {
		return 0, nil
	}
	if formatQueryDay(date) == "" {
		return 0, fmt.Errorf("%s 必须为有效的 YYYYMMDD 日期", key)
	}
	return date, nil
}
