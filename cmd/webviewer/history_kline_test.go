package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bensema/gotdx/proto"
)

func TestHistoryKLineMethods(t *testing.T) {
	for _, tc := range []struct{ key, target, market, code string }{
		{"stock_history_kline", "main", "0", "000001"},
		{"ex_history_kline", "ex", "31", "00700"},
		{"goods_history_kline", "ex", "31", "00700"},
	} {
		def := methodMap[tc.key]
		defaults := make(map[string]string)
		for _, p := range def.Params {
			defaults[p.Key] = p.Default
		}
		if def.Target != tc.target || defaults["market"] != tc.market || defaults["code"] != tc.code ||
			defaults["period"] != "0" || len(defaults) != 6 || !strings.Contains(def.Description, "未复权") {
			t.Errorf("unexpected %s definition: %+v", tc.key, def)
		}
		for _, invalid := range []map[string]string{
			{"market": "256"}, {"period": "1"}, {"start_date": "20260230"}, {"end_date": "2026-11-25"},
			{"days": "-1"}, {"start_date": "20261124", "days": "2"}, {"start_date": "20261125", "end_date": "20261124"},
		} {
			if _, _, err := runMethod(def, invalid); err == nil || strings.Contains(err.Error(), "暂不支持的方法") {
				t.Errorf("%s params=%v err=%v", tc.key, invalid, err)
			}
		}
	}
}

func TestStockHistoryKLinePayload(t *testing.T) {
	bar := proto.HistoryKLineBar{
		DateTime: time.Date(2026, 11, 25, 9, 31, 0, 0, time.Local), DateNum: 37467237,
		Open: 12.29, High: 12.43, Low: 12.23, Close: 12.4, Vol: 80000, Amount: 1000000,
	}
	got := historyKLinePayload([]proto.HistoryKLineBar{bar}, false, 7)
	want := []string{"2026-11-25 09:31:00", "12.29", "12.43", "12.23", "12.4", "80000", "1000000.00", "37467237"}
	if len(got.rows) != 1 || !slices.Equal(got.rows[0], want) || len(got.columns) != len(want) || got.warning != "" {
		t.Fatalf("unexpected raw minute: %+v", got)
	}
	index := bar
	index.UpCount, index.DownCount = 973, 1231
	got = historyKLinePayload([]proto.HistoryKLineBar{bar, index}, false, 0)
	if !slices.Equal(got.columns[7:], []string{"up_count", "down_count", "date_num"}) ||
		!slices.Equal(got.rows[1][7:9], []string{"973", "1231"}) || len(got.rows[0]) != len(got.columns) {
		t.Fatalf("index counts: %+v", got)
	}
}

func TestExtendedHistoryKLinePayload(t *testing.T) {
	// 原始下载的凌晨时刻仍属于前一晚的交易日。
	night := proto.HistoryKLineBar{DateTime: time.Date(2026, 11, 25, 0, 0, 0, 0, time.Local)}
	raw := historyKLinePayload([]proto.HistoryKLineBar{night}, true, 7)
	if !slices.Equal(raw.columns[:2], []string{"date", "time"}) || !slices.Equal(raw.rows[0][:2], []string{"2026-11-25", "00:00:00"}) || len(raw.rows[0]) != len(raw.columns) {
		t.Fatalf("raw overnight row: %+v", raw)
	}
	bars := make([]proto.HistoryKLineBar, 1500)
	bars[1499] = proto.HistoryKLineBar{
		DateTime: time.Date(2026, 11, 25, 15, 0, 0, 0, time.Local), DateNum: 20261125,
		Open: float64(float32(1.02857)), Close: 1.03426, Vol: 4294967295, Settle: 1.0321,
	}
	got := historyKLinePayload(bars, true, 4)
	if got.columns[0] != "date" || got.columns[7] != "settle" || got.rows[0][0] != "" || got.warning == "" {
		t.Fatalf("columns=%v first=%v warning=%q", got.columns, got.rows[0], got.warning)
	}
	for _, key := range []string{"ex_history_kline", "goods_history_kline"} {
		rows := displayRows(key, got.rows)
		want := []string{"2026-11-25", "1.02857", "0", "0", "1.03426", "4294967295", "0.00", "1.0321", "20261125"}
		if len(rows) != 1500 || !slices.Equal(rows[1499], want) {
			t.Errorf("%s rows=%d last=%v", key, len(rows), rows[len(rows)-1])
		}
	}
}
