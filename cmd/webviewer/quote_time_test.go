package main

import (
	"errors"
	"testing"
	"time"

	"github.com/bensema/gotdx/proto"
)

func TestDetailLastTradeAndUpdate(t *testing.T) {
	items := []proto.SecurityQuote{
		{Market: 0, Code: "000001", ServerTime: "15:33:12.000"},
		{Market: 1, Code: "600519", ServerTime: "15:30:02.000"},
		{Market: 0, Code: "000001", ServerTime: "15:33:12.000"},
		{Market: 1, Code: "000001", ServerTime: "00:00:00.000"},
		{Market: 1, Code: "600000", ServerTime: "15:30:00.000"},
	}
	calls := 0
	result := quoteDetailPayload(items, func(market uint8, code string, start uint32, count uint16) (*proto.MACTransactionsReply, error) {
		calls++
		if start != 0 || count != 1 {
			t.Fatalf("start=%d count=%d", start, count)
		}
		if code == "600000" {
			return nil, errors.New("offline")
		}
		if market == 1 && code == "000001" {
			return &proto.MACTransactionsReply{}, nil
		}
		last := proto.MACTransactionItem{Time: "15:28:37"}
		if code == "000001" {
			last.Datetime = time.Date(2026, 12, 14, 15, 26, 30, 0, time.Local)
		}
		return &proto.MACTransactionsReply{List: []proto.MACTransactionItem{last}}, nil
	})
	if calls != 4 || result.warning == "" || result.columns[2] != "last_trade_time" || result.columns[3] != "server_time" {
		t.Fatalf("calls=%d result=%+v", calls, result)
	}
	for i, want := range [][2]string{
		{"2026-12-14 15:26:30", "15:33:12"}, {"15:28:37", "15:30:02"},
		{"2026-12-14 15:26:30", "15:33:12"}, {"", ""}, {"", "15:30:00"},
	} {
		row := result.rows[i]
		if len(row) != len(result.columns) || row[2] != want[0] || row[3] != want[1] {
			t.Errorf("row %d: %v", i, row)
		}
	}
	if got := quoteDetailPayload(items, nil); got.rows[0][2] != "" || got.warning != "" || items[0].ServerTime != "15:33:12.000" {
		t.Errorf("disabled lookup or raw timestamp changed: %+v", got)
	}
}

func TestQuoteListLastTradeAndUpdate(t *testing.T) {
	for _, method := range []string{"stock_quotes", "stock_quotes_list", "stock_quotes_detail"} {
		found := false
		for _, p := range methodMap[method].Params {
			if p.Key == "last_trade" && p.Default == "true" {
				found = true
			}
		}
		if !found {
			t.Errorf("%s last_trade missing", method)
		}
		if _, _, err := runMethod(methodMap[method], map[string]string{"last_trade": "invalid"}); err == nil {
			t.Errorf("%s accepted invalid switch", method)
		}
	}
	items := []proto.QuoteListItem{{Code: "000001", ServerTime: "15:33:21.000"}, {Code: "000002", ServerTime: "15:33:21.000"}}
	got := quoteListPayload(items, func(m uint8, code string, start uint32, count uint16) (*proto.MACTransactionsReply, error) {
		if code == "000002" {
			return nil, errors.New("unavailable")
		}
		return &proto.MACTransactionsReply{List: []proto.MACTransactionItem{{Datetime: time.Date(2026, 12, 14, 15, 26, 30, 0, time.Local)}}}, nil
	})
	if got.columns[2] != "last_trade_time" || got.columns[3] != "server_time" || got.rows[0][2] != "2026-12-14 15:26:30" || got.rows[1][2] != "" || got.warning == "" {
		t.Fatalf("missing trade or warning: %+v", got)
	}
	for _, row := range got.rows {
		if len(row) != len(got.columns) || row[3] != "15:33:21" {
			t.Errorf("invalid snapshot: %v", row)
		}
	}
}
