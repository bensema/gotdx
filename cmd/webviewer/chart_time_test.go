package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bensema/gotdx/proto"
)

func TestDisplayRowsPreservesLatestTime(t *testing.T) {
	rows := make([][]string, 1200)
	rows[1199] = []string{"2026-12-14", "15:00:00"}
	for _, method := range []string{"mac_tick_charts", "mac_transactions", "mac_symbol_bars", "mac_ex_symbol_bars", "goods_history_transaction", "goods_kline", "ex_history_transaction", "stock_history_transaction_trans"} {
		if got := displayRows(method, rows); len(got) != 1200 || got[1199][1] != "15:00:00" {
			t.Errorf("%s latest record missing, got %d rows", method, len(got))
		}
	}
	if got := displayRows("stock_list_range", rows); len(got) != 1000 {
		t.Fatalf("stock list returned %d rows", len(got))
	}
}

func TestViewerTradeActionAndMissingTime(t *testing.T) {
	live := rowsFromTransaction([]proto.TransactionData{{Time: "14:56", BuyOrSell: 1, Action: "SELL"}})
	history := rowsFromHistoryTransaction([]proto.HistoryTransactionData{{BuyOrSell: 0, Action: "BUY"}})
	if live[0][4] != "SELL" || history[0][4] != "BUY" || history[0][0] != "" {
		t.Fatalf("live=%v history=%v", live, history)
	}
	if row := rowsFromMACSymbolInfo(&proto.MACSymbolInfoReply{})[0]; row[3] != "" {
		t.Fatalf("unexpected missing date: %v", row)
	}
}

func TestMinuteChartSessionAndWindow(t *testing.T) {
	points := make([]proto.MinuteTimeData, 240)
	points[120] = proto.MinuteTimeData{Price: 11.94, Avg: 11.9579, Vol: 12115}
	chart := minuteChartPayload(0, 0, points, 0, 0)
	if !slices.Equal(chart.columns, []string{"index", "time", "price", "avg", "vol"}) || len(chart.rows) != 240 || !strings.Contains(chart.warning, "推算") {
		t.Fatalf("columns=%v rows=%d warning=%q", chart.columns, len(chart.rows), chart.warning)
	}
	for i, want := range map[int]string{0: "09:31", 119: "11:30", 120: "13:01", 239: "15:00"} {
		if got := chart.rows[i][1]; got != want {
			t.Errorf("time[%d] = %s, want %s", i, got, want)
		}
	}
	page := minuteChartPayload(1, 0, points, 119, 2)
	if len(page.rows) != 2 || !slices.Equal(page.rows[1], []string{"120", "13:01", "11.94", "11.9579", "12115"}) || len(page.raw.([]proto.MinuteTimeData)) != 240 {
		t.Fatalf("rows=%v", page.rows)
	}
	for _, tc := range []struct {
		start, count uint16
		want         int
	}{
		{239, 10, 1}, {239, 0, 1}, {240, 1, 0}, {65535, 65535, 0},
	} {
		if n := len(minuteChartPayload(2, 0, points, tc.start, tc.count).rows); n != tc.want {
			t.Errorf("start=%d count=%d: got %d rows", tc.start, tc.count, n)
		}
	}
}

func TestHistoryTickDateAndUncertainSessions(t *testing.T) {
	points := []proto.HistoryMinuteTimeData{{Price: 10.92, Avg: 10.9233, Vol: 23457}}
	chart := minuteChartPayload(2, 20260316, points, 0, 0)
	if !slices.Equal(chart.rows[0], []string{"0", "2026-03-16", "09:31", "10.92", "10.9233", "23457"}) {
		t.Fatalf("history=%v", chart.rows)
	}
	for _, chart := range []queryPayload{
		minuteChartPayload(3, 20260230, points, 0, 0),
		minuteChartPayload(1, 20260230, make([]proto.MinuteTimeData, 241), 0, 0),
	} {
		if chart.rows[0][1] != "" || chart.rows[0][2] != "" {
			t.Errorf("unexpected date/time: %v", chart.rows[0])
		}
	}
}

func TestChartTradeDateAndSeconds(t *testing.T) {
	day := time.Date(2026, 3, 16, 21, 1, 0, 0, time.FixedZone("market", 8*3600))
	items := []proto.MACQuoteChartItem{{DateTime: day, Time: "21:01:00", Price: 10.92, PreClose: 10.93}}
	chart := macChartPayload(items, items)
	if got := chart.rows[0]; len(got) != len(chart.columns) || got[0] != "2026-03-16" || got[1] != "21:01:00" || got[6] != "10.93" {
		t.Fatalf("MAC chart=%v", got)
	}
	rows := rowsFromMACTransactions([]proto.MACTransactionItem{
		{Datetime: day.Add(23 * time.Second), Time: "21:01:23"},
		{Time: "00:35:12"},
	})
	if rows[0][0] != "2026-03-16" || rows[0][1] != "21:01:23" || rows[1][0] != "" || rows[1][1] != "00:35:12" {
		t.Fatalf("MAC transactions=%v", rows)
	}
	ticks := rowsFromMACTickCharts(&proto.MACTickChartsReply{Charts: []proto.MACTickChartDay{
		{Date: "2026-03-16", PreClose: 10.93, Ticks: []proto.MACTickChartItem{{Time: "09:31:00", Price: 10.92}}},
	}})
	if !slices.Equal(ticks[0][:4], []string{"2026-03-16", "09:31:00", "10.92", "10.93"}) {
		t.Fatalf("MAC multi-day chart=%v", ticks)
	}
	exTicks := rowsFromExTick("2026-03-16", []proto.ExTickChartData{{Time: "21:00"}})
	exTrades := rowsFromExHistoryTransaction("2026-03-16", []proto.ExHistoryTransactionItem{{Time: "00:35"}})
	if exTicks[0][0] != "2026-03-16" || exTicks[0][1] != "21:00" || exTrades[0][0] != "2026-03-16" || exTrades[0][1] != "00:35" {
		t.Fatalf("extended ticks=%v transactions=%v", exTicks, exTrades)
	}
}

func TestHistoryTransactionDateAndPreClose(t *testing.T) {
	reply := &proto.GetHistoryTransactionDataWithTransReply{
		PreClose: 10.93,
		List: []proto.HistoryTransactionDataWithTrans{{
			Time:  time.Date(2026, 3, 16, 15, 0, 0, 0, time.Local),
			Price: 10.92, Vol: 7581, Num: 1, Action: "BUY",
		}},
	}
	if row := rowsFromHistoryTransactionWithTrans(reply)[0]; !slices.Equal(row, []string{"2026-03-16 15:00", "10.92", "10.93", "7581", "1", "BUY"}) {
		t.Fatalf("unexpected trade: %v", row)
	}
}

func TestHistoryOrderTimes(t *testing.T) {
	reply := &proto.GetHistoryOrdersReply{PreClose: 10.93, List: make([]proto.HistoryOrderData, 240)}
	chart := historyOrdersPayload(0, 20260316, reply)
	if chart.rows[120][0] != "2026-03-16" || chart.rows[120][1] != "13:01" || chart.rows[120][3] != "10.93" || !strings.Contains(chart.warning, "推算") {
		t.Fatalf("unexpected order row: %v", chart.rows[120])
	}
	reply.List = reply.List[:4]
	if row := historyOrdersPayload(0, 20260316, reply).rows[0]; row[1] != "" {
		t.Fatalf("unexpected time in short order series: %v", row)
	}
}

func TestMissingChartDatesAndSampling(t *testing.T) {
	for _, rows := range [][][]string{
		rowsFromMACSymbolBars([]proto.MACSymbolBar{{}}),
		rowsFromExKLine([]proto.ExKLineItem{{}}),
		rowsFromSecurityBars([]proto.SecurityBar{{}}),
		rowsFromExTick("0000-00-00", []proto.ExTickChartData{{}}),
		rowsFromHistoryTransaction([]proto.HistoryTransactionData{{}}),
		macChartPayload([]proto.MACQuoteChartItem{{DateTime: time.Date(0, 0, 0, 9, 31, 0, 0, time.Local)}}, nil).rows,
	} {
		if rows[0][0] != "" {
			t.Errorf("invalid date displayed: %v", rows)
		}
	}
	if got := rowsFromSampling(0, []float64{11.75})[0]; !slices.Equal(got, []string{"0", "11.75", "", ""}) {
		t.Errorf("unexpected missing reference: %v", got)
	}
	if got := rowsFromSampling(12, []float64{11.75})[0]; !slices.Equal(got, []string{"0", "11.75", "12.00", "-0.25"}) {
		t.Errorf("unexpected reference: %v", got)
	}
}
