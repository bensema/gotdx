package gotdx

import (
	"encoding/binary"
	"testing"
	"time"

	"github.com/bensema/gotdx/proto"
	"github.com/bensema/gotdx/types"
)

// 两个协议均从最新端偏移，单页内部从旧到新。K 线每页还要预留一根前收基准。
func TestMACTimeOrderAcrossPages(t *testing.T) {
	const end = 54000
	le := binary.LittleEndian
	addr, stop := fakeMACServer(t, func(method uint16, p []byte) []byte {
		switch method {
		case proto.KMSG_MACTRANSACTIONS:
			start, n := le.Uint32(p[28:]), le.Uint16(p[32:])
			data := make([]byte, 39+18*int(n))
			le.PutUint32(data[24:], 20261214)
			le.PutUint16(data[29:], n)
			le.PutUint32(data[31:], start)
			le.PutUint32(data[35:], 5000)
			for i := 0; i < int(n); i++ {
				le.PutUint32(data[39+18*i:], end-start-uint32(n)+1+uint32(i))
			}
			return data
		case proto.KMSG_MACSYMBOLBARS:
			start, n := le.Uint32(p[28:]), min(le.Uint16(p[32:]), uint16(700))
			data := make([]byte, 33+36*int(n))
			data[24] = 13
			le.PutUint16(data[27:], n)
			le.PutUint32(data[29:], start)
			for i := 0; i < int(n); i++ {
				row := data[33+36*i:]
				le.PutUint32(row, 20261214)
				le.PutUint32(row[4:], end-start-uint32(n)+1+uint32(i))
			}
			return data
		}
		return nil
	})
	defer stop()
	client := NewMAC(WithMacTCPAddress(addr), WithMacTCPAddressPool(), WithPoolSize(1), WithTimeoutSec(2))
	defer client.Disconnect()
	const start = 3
	const size = 1005
	trades, err := client.MACTransactionsWithDate(0, "000001", start, size, 20261214)
	if err != nil || len(trades) != size {
		t.Fatalf("trades %d err %v", len(trades), err)
	}
	last := time.Date(2026, 12, 14, 15, 0, 0, 0, time.Local).Add(-start * time.Second)
	for i, tr := range trades {
		want := last.Add(-time.Duration(size-i-1) * time.Second)
		if !tr.Datetime.Equal(want) {
			t.Errorf("trade %d got %v want %v", i, tr.Datetime, want)
			break
		}
	}
	bars, err := client.MACSymbolBars(0, "000001", types.KLINE_TYPE_SECONDS, 1, start, size, 0)
	if err != nil || len(bars) != size {
		t.Fatalf("bars %d err %v", len(bars), err)
	}
	for i, b := range bars {
		want := last.Add(-time.Duration(size-i-1) * time.Second)
		if !b.DateTime.Equal(want) {
			t.Fatalf("bar %d got %v want %v", i, b.DateTime, want)
		}
	}
}

func TestMACBarSessionDates(t *testing.T) {
	le := binary.LittleEndian
	addr, stop := fakeMACServer(t, func(method uint16, p []byte) []byte {
		if method != proto.KMSG_MACSYMBOLBARS {
			return nil
		}
		data := make([]byte, 33+36*2)
		data[24] = p[24]
		le.PutUint16(data[27:], 2)
		row := data[33+36:]
		le.PutUint32(row, 20261214)
		if p[24] == types.KLINE_TYPE_SECONDS {
			le.PutUint32(row[4:], 17982)
		}
		return data
	})
	defer stop()
	calendar := newTestFuturesCalendar(t, []testCalendarRow{{"SHFE", "20261214", "20261211"}})
	client := NewMAC(WithMacTCPAddress(addr), WithMacTCPAddressPool(), WithPoolSize(1), WithTimeoutSec(2), WithFuturesCalendarPath(calendar))
	defer client.Disconnect()
	for _, tc := range []struct {
		market uint8
		code   string
		period uint16
		want   string
	}{
		{types.ExCategorySHFutures, "AU2702", types.KLINE_TYPE_DAILY, "2026-12-14 00:00:00"},
		{types.ExCategorySHFutures, "AU2702", types.KLINE_TYPE_1MIN, "2026-12-12 00:00:00"},
		{types.ExCategoryUSStock, "TSLA", types.KLINE_TYPE_DAILY, "2026-12-14 00:00:00"},
		{types.ExCategoryUSStock, "TSLA", types.KLINE_TYPE_EXHQ_1MIN, "2026-12-15 00:00:00"},
		{types.ExCategoryUSStock, "TSLA", types.KLINE_TYPE_SECONDS, "2026-12-15 04:59:42"},
	} {
		bars, err := client.GoodsKLine(tc.market, tc.code, tc.period, 0, 1, 1, 0)
		if err != nil || len(bars) != 1 {
			t.Fatalf("%s period %d bars %d err %v", tc.code, tc.period, len(bars), err)
		}
		if b := bars[0]; b.DateTime.Format(time.DateTime) != tc.want || b.RawYMD != 20261214 {
			t.Errorf("%s period %d got %+v want %s", tc.code, tc.period, b, tc.want)
		}
	}
}
