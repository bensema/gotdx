package main

import (
	"fmt"
	"strconv"
	"time"

	"github.com/bensema/gotdx/proto"
	"github.com/bensema/gotdx/types"
)

// 按时间升序返回的序列截取前 1000 行会丢失最新数据。
func displayRows(method string, rows [][]string) [][]string {
	switch method {
	case "mac_tick_charts", "ex_tick_chart", "goods_tick_chart", "mac_quotes", "mac_ex_quotes",
		"stock_history_kline", "ex_history_kline", "goods_history_kline",
		"stock_kline", "stock_kline_offset", "ex_kline", "ex_kline2", "mac_symbol_bars", "mac_ex_symbol_bars", "goods_kline",
		"stock_transaction", "stock_history_transaction", "stock_history_transaction_trans", "stock_history_orders",
		"mac_transactions", "ex_history_transaction", "goods_history_transaction":
		return rows
	}
	return limitRows(rows, 1000)
}

const samplingNotice = "缩略采样未提供每个点的时间，按返回顺序排列。"
const stockMinuteNotice = "时间按沪深京常规交易时段推算，标记每分钟结束时刻。"

// MAC 部分报文没有交易日，零日期经过 time.Date 归一化后也可能成为负年份。
func formatTradingTime(t time.Time, layout string) string {
	if t.IsZero() || t.Year() < 1 {
		return ""
	}
	return t.Format(layout)
}

func validTradingDay(date string) string {
	if date == "1900-01-01" {
		return ""
	}
	d, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return ""
	}
	return formatTradingTime(d, time.DateOnly)
}

func formatQueryDay(date uint32) string {
	if date == 19000101 {
		return ""
	}
	d, err := time.Parse("20060102", strconv.FormatUint(uint64(date), 10))
	if err != nil {
		return ""
	}
	return formatTradingTime(d, time.DateOnly)
}

// 主站分时报文不含时间。沪深京常规交易日按分钟结束点标记，跳过午休。
func stockMinuteEnd(index int) string {
	if index < 0 || index >= 240 {
		return ""
	}
	minutes := 9*60 + 31 + index
	if index >= 120 {
		minutes += 90
	}
	return fmt.Sprintf("%02d:%02d", minutes/60, minutes%60)
}

func minuteChartPayload[T proto.MinuteTimeData | proto.HistoryMinuteTimeData](market uint8, date uint32, points []T, start, count uint16) queryPayload {
	day := formatQueryDay(date)
	columns := []string{"index", "time", "price", "avg", "vol"}
	if date != 0 {
		columns = []string{"index", "date", "time", "price", "avg", "vol"}
	}
	first := min(int(start), len(points))
	end := len(points)
	if count != 0 {
		end = min(end, first+int(count))
	}
	regular := types.Market(market) <= types.MarketBJ && len(points) <= 240
	notice := "该市场或点数不符合沪深京常规分时，缺少时间戳，按序号展示。"
	if regular {
		notice = stockMinuteNotice
	}
	rows := make([][]string, 0, end-first)
	for i := first; i < end; i++ {
		point := proto.MinuteTimeData(points[i])
		clock := ""
		if regular {
			clock = stockMinuteEnd(i)
		}
		row := []string{strconv.Itoa(i)}
		if date != 0 {
			row = append(row, day)
		}
		rows = append(rows, append(row, clock, formatFloat(point.Price), strconv.FormatFloat(point.Avg, 'f', 4, 64), strconv.Itoa(point.Vol)))
	}
	return queryPayload{columns: columns, rows: rows, raw: points, warning: notice}
}

// MAC 分时日期来自协议交易日，和时分秒分列以免把夜盘交易日当成自然日。
func macChartPayload(items []proto.MACQuoteChartItem, raw any) queryPayload {
	rows := rowsFromMACQuoteChart(items)
	for i, item := range items {
		day := formatTradingTime(item.DateTime, time.DateOnly)
		rows[i] = append(append([]string{day}, rows[i]...), formatFloat(item.PreClose))
	}
	return queryPayload{
		columns: []string{"date", "time", "price", "avg", "vol", "momentum", "pre_close"},
		rows:    rows,
		raw:     raw,
	}
}
