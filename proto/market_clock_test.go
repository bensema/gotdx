package proto

import (
	"encoding/binary"
	"encoding/hex"
	"testing"
	"time"

	"github.com/bensema/gotdx/types"
)

func TestIndexBarClock(t *testing.T) {
	// 999999 主站 0x0523 秒线的前两根。每根的末尾四个零字节是涨跌家数。
	data, err := hex.DecodeString("02003af22d2bb8aabb03b8aabb03b8aabb03b8aabb03f8fac749123c1c4d000000003df22d2b9cacbb039cacbb039cacbb039cacbb0320e7b04991340a4d00000000")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		period uint16
		want   string
	}{
		{types.KLINE_TYPE_SECONDS, "2026-12-14 14:57:01"},
		{types.KLINE_TYPE_1MIN, "2026-12-14 09:32:00"},
	} {
		if tc.period == types.KLINE_TYPE_1MIN {
			// 涨跌家数 1101/670 恰好也能解成 2004 年 11 月的时间。
			binary.LittleEndian.PutUint32(data[2:], (2026-2004)<<11|1214|571<<16)
			binary.LittleEndian.PutUint32(data[30:], 1101|670<<16)
			binary.LittleEndian.PutUint32(data[34:], (2026-2004)<<11|1214|572<<16)
		}
		q := NewGetSecurityBars(&GetSecurityBarsRequest{Category: tc.period})
		if err := q.ParseResponse(&RespHeader{}, data); err != nil {
			t.Fatal(err)
		}
		if b := q.Response().List[0]; b.DateTime.Format(time.DateTime) != tc.want || b.Open != 3631.9 {
			t.Errorf("generic K line = %+v", b)
		}
		idx := NewGetIndexBars(&GetIndexBarsRequest{Category: tc.period})
		if err := idx.ParseResponse(&RespHeader{}, data); err != nil {
			t.Fatal(err)
		}
		if b := idx.Response().List[0]; b.DateTime.Format(time.DateTime) != tc.want || b.Open != 3631.9 {
			t.Errorf("index K line = %+v", b)
		}
	}
}

func TestExtendedUSBarClock(t *testing.T) {
	const ymd = (2025-2004)<<11 | 1231
	for _, tc := range []struct {
		market uint8
		period uint16
		raw    uint32
		want   string
	}{
		{74, 7, ymd | 1439<<16, "2025-12-31 23:59:00"},
		{74, 7, ymd, "2026-01-01 00:00:00"},
		{74, 0, ymd | 300<<16, "2026-01-01 05:00:00"},
		{74, 13, uint32((time.Date(2025, 12, 31, 4, 59, 42, 0, time.Local).Sub(time.Date(2003, 12, 31, 0, 0, 0, 0, time.Local))) / time.Second), "2026-01-01 04:59:42"},
		{74, 4, 20251231, "2025-12-31 15:00:00"},
		{31, 7, ymd, "2025-12-31 00:00:00"},
	} {
		for _, size := range []int{20, 42} {
			data := make([]byte, size+2*32)
			data[0] = tc.market
			binary.LittleEndian.PutUint16(data[size-2:], 2)
			binary.LittleEndian.PutUint32(data[size:], tc.raw)
			binary.LittleEndian.PutUint32(data[size+32:], tc.raw)
			var rows []ExKLineItem
			if size == 20 {
				binary.LittleEndian.PutUint16(data[10:], tc.period)
				msg := NewExGetKLine(&ExGetKLineRequest{})
				if err := msg.ParseResponse(&RespHeader{}, data); err != nil {
					t.Fatal(err)
				}
				rows = msg.Response().List
			} else {
				binary.LittleEndian.PutUint16(data[24:], tc.period)
				msg := NewExGetKLine2(&ExGetKLine2Request{})
				if err := msg.ParseResponse(&RespHeader{}, data); err != nil {
					t.Fatal(err)
				}
				rows = msg.Response().List
			}
			if len(rows) != 1 || rows[0].DateTime.Format(time.DateTime) != tc.want {
				t.Errorf("header %d: got %+v, want %s", size, rows, tc.want)
			}
		}
	}
}

func TestInvalidMarketClock(t *testing.T) {
	for _, tc := range []struct {
		period uint16
		raw    uint32
	}{
		{4, 20260229}, {4, 20260431}, {7, (2026-2004)<<11 | 230 | 571<<16}, {13, 0},
	} {
		if got, ok := decodeDateNum(tc.period, tc.raw, false); ok || !got.IsZero() {
			t.Errorf("decoded invalid date %d to %v", tc.raw, got)
		}
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], tc.raw)
		if got := GetTime(b, tc.period); !got.IsZero() {
			t.Errorf("GetTime invalid date %d = %v", tc.raw, got)
		}
	}
}

func TestAuctionAndUnusualInvalidClock(t *testing.T) {
	for _, tc := range []struct {
		hour, minute, second uint16
	}{{24, 0, 0}, {9, 0, 60}} {
		data := make([]byte, 2+16)
		data[0] = 1
		binary.LittleEndian.PutUint16(data[2:], tc.hour*60+tc.minute)
		data[17] = byte(tc.second)
		if err := NewGetAuction(&GetAuctionRequest{}).ParseResponse(&RespHeader{}, data); err == nil {
			t.Errorf("auction accepted invalid time %+v", tc)
		}
		record := make([]byte, 32)
		record[29] = byte(tc.hour)
		binary.LittleEndian.PutUint16(record[30:], tc.minute*100+tc.second)
		if got := decodeUnusualRecord(record).Time; got != "" {
			t.Errorf("unusual time = %q, want empty", got)
		}
	}
}

func TestIndexBarLunchClock(t *testing.T) {
	now := time.Now()
	morning := time.Date(now.Year(), now.Month(), now.Day(), 11, 30, 0, 0, now.Location())
	noon := morning.Add(90 * time.Minute)
	after := IndexBar{DateTime: noon, Hour: 13}
	got := FixKlineTimeIndexBar([]IndexBar{after})
	if got[0].DateTime != morning || got[0].Hour != 11 || got[0].Minute != 30 {
		t.Errorf("wrong lunch correction %+v", got[0])
	}
	got = FixKlineTimeIndexBar([]IndexBar{{DateTime: morning, Hour: 11, Minute: 30}, after})
	if got[1] != after {
		t.Errorf("duplicate lunch time %+v", got)
	}
}

func TestServerClockMissing(t *testing.T) {
	info := NewInfo()
	ex := NewExServerInfo()
	for _, tc := range []struct {
		date, clock uint32
		want        string
	}{
		{20261214, 0, "2026-12-14 00:00:00"}, {0, 0, ""}, {20260229, 94500, ""}, {20261214, 136060, ""},
	} {
		data := make([]byte, 427)
		for _, pos := range []int{80, 397} {
			binary.LittleEndian.PutUint32(data[pos:], tc.date)
			binary.LittleEndian.PutUint32(data[pos+4:], tc.clock)
		}
		if err := info.ParseResponse(&RespHeader{}, data); err != nil {
			t.Fatal(err)
		}
		if err := ex.ParseResponse(&RespHeader{}, data); err != nil {
			t.Fatal(err)
		}
		if info.Response().TimeNow != tc.want || ex.Response().TimeNow != tc.want {
			t.Errorf("main=%q ex=%q, want %q", info.Response().TimeNow, ex.Response().TimeNow, tc.want)
		}
	}
	mainLogin := NewHello1()
	exLogin := NewExLogin()
	if err := mainLogin.ParseResponse(&RespHeader{}, make([]byte, 189)); err != nil {
		t.Fatal(err)
	}
	if err := exLogin.ParseResponse(&RespHeader{}, make([]byte, 299)); err != nil {
		t.Fatal(err)
	}
	if mainLogin.Response().DateTime != "" || exLogin.Response().DateTime != "" {
		t.Errorf("invalid login times %s %s", mainLogin.Response().DateTime, exLogin.Response().DateTime)
	}
}

func TestTransactionClockBounds(t *testing.T) {
	minute := uint16(24*60 + 5)
	data := []byte{1, 0, byte(minute), byte(minute >> 8), 1, 2, 3, 1, 0}
	main := NewGetTransactionData(nil)
	if err := main.ParseResponse(&RespHeader{}, data); err != nil {
		t.Fatal(err)
	}
	if got := main.Response().List[0].Time; got != "00:05" {
		t.Errorf("clock = %q", got)
	}
	if err := main.ParseResponse(&RespHeader{}, data[:3]); err == nil {
		t.Error("truncated minute accepted")
	}
	hist := NewGetHistoryTransactionData(&GetHistoryTransactionDataRequest{Date: 20261211})
	raw := append([]byte{1, 0, 0, 0, 0, 0}, data[2:]...)
	if err := hist.ParseResponse(&RespHeader{}, raw); err != nil {
		t.Fatal(err)
	}
	if got := hist.Response().List[0].Time.Format(time.DateTime); got != "2026-12-11 00:05:00" {
		t.Errorf("clock = %q", got)
	}
	if err := hist.ParseResponse(&RespHeader{}, raw[:7]); err == nil {
		t.Error("truncated history accepted")
	}
	withTrans := NewGetHistoryTransactionDataWithTrans(&GetHistoryTransactionDataRequest{Date: 20261211})
	if err := withTrans.ParseResponse(&RespHeader{}, raw); err != nil {
		t.Fatal(err)
	}
	if got := withTrans.Response().List[0].Time.Format(time.DateTime); got != "2026-12-11 00:05:00" {
		t.Errorf("clock = %q", got)
	}
}

func TestExtendedClockMidnight(t *testing.T) {
	data := make([]byte, 42+2*18)
	binary.LittleEndian.PutUint32(data[24:], 20261211)
	binary.LittleEndian.PutUint16(data[40:], 2)
	binary.LittleEndian.PutUint16(data[42:], 1438)
	binary.LittleEndian.PutUint16(data[60:], 1439)
	obj := NewExGetHistoryTickChart(&ExGetHistoryTickChartRequest{})
	if err := obj.ParseResponse(&RespHeader{}, data); err != nil {
		t.Fatal(err)
	}
	got := obj.Response()
	if got.Date != "2026-12-11" || got.List[0].Time != "23:59" || got.List[1].Time != "00:00" {
		t.Fatalf("%+v", got)
	}
	binary.LittleEndian.PutUint32(data[24:], 20260229)
	if err := obj.ParseResponse(&RespHeader{}, data); err != nil {
		t.Fatal(err)
	}
	if obj.Response().Date != "" {
		t.Errorf("invalid date = %q", obj.Response().Date)
	}
}
