package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/bensema/gotdx/proto"
)

func snapshotTime(value string) string {
	if value == "00:00:00.000" || value == "00:00:00" {
		return ""
	}
	return strings.TrimSuffix(value, ".000")
}

type transactionLookup func(market uint8, code string, start uint32, count uint16) (*proto.MACTransactionsReply, error)

var lastTradeParam = methodParam{Key: "last_trade", Label: "查询最后成交", Type: "text", Default: "true", Help: "每只证券额外查询一次 MAC 逐笔，关闭后仅查主站"}

func withQuoteTrades(enabled bool, count int, build func(transactionLookup) queryPayload) queryPayload {
	if !enabled || count == 0 {
		return build(nil)
	}
	mac := newMACClient()
	defer mac.Disconnect()
	if err := mac.ConnectMAC(); err != nil {
		result := build(nil)
		result.warning = "MAC 逐笔连接失败，仅显示主站行情。" + err.Error()
		return result
	}
	return build(mac.GetMACTransactions)
}

func quoteDetailPayload(items []proto.SecurityQuote, lookup transactionLookup) queryPayload {
	result := queryPayload{
		columns: []string{"market", "code", "last_trade_time", "server_time", "price", "open", "high", "low", "vol", "amount", "turnover", "pre_close"},
		rows:    rowsFromQuoteDetail(items),
		raw:     items,
	}
	return fillLastTrades(result, lookup, func(i int) quoteKey {
		return quoteKey{items[i].Market, items[i].Code}
	})
}

func quoteListPayload(items []proto.QuoteListItem, lookup transactionLookup) queryPayload {
	result := queryPayload{
		columns: []string{"market", "code", "last_trade_time", "server_time", "price", "pre_close", "change", "vol", "amount", "rise_speed", "turnover"},
		rows:    rowsFromQuoteList(items),
		raw:     items,
	}
	return fillLastTrades(result, lookup, func(i int) quoteKey {
		return quoteKey{items[i].Market, items[i].Code}
	})
}

type quoteKey struct {
	market uint8
	code   string
}

// 快照更新与最后成交是两个独立事件。每个市场和代码组合只查询一次。
func fillLastTrades(result queryPayload, lookup transactionLookup, keyAt func(int) quoteKey) queryPayload {
	if lookup == nil {
		return result
	}
	seen := make(map[quoteKey]string)
	var unavailable int
	for i, row := range result.rows {
		k := keyAt(i)
		when, ok := seen[k]
		if !ok {
			trades, err := lookup(k.market, k.code, 0, 1)
			if err == nil && trades != nil && len(trades.List) != 0 {
				last := trades.List[len(trades.List)-1]
				when = formatTradingTime(last.Datetime, time.DateTime)
				if when == "" {
					when = snapshotTime(last.Time)
				}
			}
			seen[k] = when
			if when == "" {
				unavailable++
			}
		}
		row[2] = when
	}
	if unavailable != 0 {
		result.warning = fmt.Sprintf("%d 只证券未取得最新逐笔成交，最后成交时间留空。", unavailable)
	}
	return result
}
