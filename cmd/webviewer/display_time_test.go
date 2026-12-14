package main

import (
	"testing"
	"time"

	"github.com/bensema/gotdx/proto"
)

func TestDisplayBarTimeByPeriod(t *testing.T) {
	for _, method := range []string{"stock_kline", "stock_kline_offset", "ex_kline", "ex_kline2", "mac_symbol_bars", "mac_ex_symbol_bars", "goods_kline"} {
		for _, period := range []uint16{0, 4, 5, 6, 7, 8, 9, 10, 11, 13} {
			v := "2026-12-14 09:31:27"
			result := queryPayload{columns: []string{"datetime"}, rows: [][]string{{v}, {""}}, raw: v}
			field := "period"
			if method == "stock_kline" || method == "stock_kline_offset" {
				field = "category"
			}
			displayBarDates(method, map[string]any{field: period}, &result)
			want, name := v, "datetime"
			switch period {
			case 4, 5, 6, 9, 10, 11:
				want, name = "2026-12-14", "date"
			}
			if result.rows[0][0] != want || result.rows[1][0] != "" || result.columns[0] != name || result.raw != v {
				t.Errorf("%s period %d: %+v", method, period, result)
			}
		}
	}
}

func TestDisplayDatesAndClocks(t *testing.T) {
	for v, want := range map[uint32]string{0: "", 93005: "09:30:05", 153321: "15:33:21", 235959: "23:59:59", 91560: "", 999999: ""} {
		if got := formatMACField("server_update_time", v); got != want {
			t.Errorf("%v => %s", v, got)
		}
	}
	if formatMACField("server_update_date", uint32(20261214)) != "2026-12-14" || formatMACField("server_update_date", uint32(20260229)) != "" {
		t.Fatal("invalid date conversion")
	}
	for _, tc := range []struct {
		column string
		value  any
		want   string
	}{
		{"rq", "20261214", "2026-12-14"},
		{"dataDate", float64(20261214), "2026-12-14"},
		{"time", float64(93105), "09:31:05"},
		{"Code", "000001", "000001"},
		{"rq", "2026-12-14 00:00:00", "2026-12-14"},
		{"rq", "2026-12-14 09:30:00", "2026-12-14 09:30:00"},
	} {
		if got := displayICFQSTime(tc.column, tc.value); got != tc.want {
			t.Errorf("%s=%v, got %s", tc.column, tc.value, got)
		}
	}
	if got := formatMACTradingSessions([]proto.MACTradingSession{{OpenMinutes: 570, CloseMinutes: 690}, {OpenMinutes: 900, CloseMinutes: 900}}); got != "09:30-11:30" {
		t.Errorf("sessions: %s", got)
	}
	if got := rowsFromExQuotes([]proto.ExQuoteItem{{Date: "1900-01-01"}}); got[0][1] != "" {
		t.Errorf("placeholder date %v", got)
	}
	at := time.Date(2026, 11, 25, 0, 0, 0, 0, time.Local)
	got := rowsFromMACTransactions([]proto.MACTransactionItem{{Datetime: at, Time: "00:00:00"}})
	if got[0][0] != "2026-11-25" || got[0][1] != "00:00:00" {
		t.Errorf("lost midnight: %v", got)
	}
}

func TestTopicKLineDateColumn(t *testing.T) {
	table := map[string]any{"ColName": []any{"N001"}, "Content": []any{[]any{"20261214"}}}
	raw := map[string]any{"ResultSets": []any{table, table}}
	if got := topicKLinePayload(raw, 0).rows[0][0]; got != "2026-12-14" {
		t.Errorf("expected date, got %s", got)
	}
	if topicKLinePayload(raw, 1).rows[0][0] != "20261214" || payloadFromICFQSTable(raw, 0).rows[0][0] != "20261214" {
		t.Error("unrelated table or raw values changed")
	}
}

func TestQueryDateValidation(t *testing.T) {
	for _, def := range methodDefs {
		if def.Target == "icfqs" {
			continue
		}
		for _, p := range def.Params {
			if p.Type != "number" || (p.Key != "date" && p.Key != "query_date") {
				continue
			}
			if _, _, err := runMethod(def, map[string]string{p.Key: "20260229"}); err == nil {
				t.Errorf("%s accepted invalid date", def.Key)
			}
		}
	}
	if _, err := parseTradingDate(map[string]string{"date": "0"}, "date", 20260316); err == nil {
		t.Error("missing history date")
	}
	if _, err := parseTradingDate(nil, "query_date", 0); err != nil {
		t.Error(err)
	}
}
