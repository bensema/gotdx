package proto

import (
	"encoding/binary"
	"encoding/json"
	"testing"
	"time"
)

func TestMACSummaryDatesAndSeconds(t *testing.T) {
	for _, v := range [][2]uint32{{0, 0}, {20260229, 93000}, {20261214, 240000}, {20261214, 126000}, {20261214, 93160}} {
		if got := formatMACQuoteDateTime(v[0], v[1]); !got.IsZero() {
			t.Errorf("invalid snapshot %v became %v", v, got)
		}
	}
	if got := formatMACQuoteDateTime(20261214, 153312).Format(time.DateTime); got != "2026-12-14 15:33:12" {
		t.Errorf("post-close %s", got)
	}
	for _, d := range []uint32{0, 20260229, 20261314} {
		if formatMACServerDate(d) != "" || formatMACDate(d) != "" || !combineMACDateTime(d, 1).IsZero() {
			t.Errorf("invalid date %d", d)
		}
	}
	if got := combineMACDateTime(20261214, 53818).Format(time.DateTime); got != "2026-12-14 14:56:58" {
		t.Errorf("bar lost seconds: %s", got)
	}
}

func TestMACEmptyQuoteSummary(t *testing.T) {
	// 扩展站历史分时有交易日，尾部汇总时间可能全为零。
	data := make([]byte, 35+2*18+120)
	binary.LittleEndian.PutUint32(data[24:], 20261211)
	data[33] = 2
	binary.LittleEndian.PutUint16(data[35:], 1350)
	binary.LittleEndian.PutUint16(data[53:], 1739)
	m := NewMACQuotes(nil)
	if err := m.ParseResponse(&RespHeader{}, data); err != nil {
		t.Fatal(err)
	}
	r := m.Response()
	if !r.DateTime.IsZero() || r.ChartData[0].Time != "22:31:00" || r.ChartData[1].Time != "05:00:00" || r.ChartData[1].DateTime.Format(time.DateOnly) != "2026-12-11" {
		t.Errorf("quote %+v", r)
	}
	if _, err := json.Marshal(r); err != nil {
		t.Errorf("marshal summary: %v", err)
	}
	if err := NewMACQuotes(nil).ParseResponse(&RespHeader{}, data[:len(data)-1]); err == nil {
		t.Error("accepted truncated summary")
	}
}

func TestMACTransactionsMissingDay(t *testing.T) {
	data := make([]byte, 39+18)
	data[29] = 1
	binary.LittleEndian.PutUint32(data[39:], 15*3600+26*60+30)
	msg := NewMACTransactions(nil)
	if err := msg.ParseResponse(&RespHeader{}, data); err != nil {
		t.Fatal(err)
	}
	tr := msg.Response().List[0]
	if tr.Time != "15:26:30" || !tr.Datetime.IsZero() {
		t.Errorf("missing day %+v", tr)
	}
}
