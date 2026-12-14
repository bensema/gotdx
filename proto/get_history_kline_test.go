package proto

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"math"
	"strings"
	"testing"
	"time"
)

func TestHistoryKLineBuildRequest(t *testing.T) {
	stock := NewGetHistoryKLine(&GetHistoryKLineRequest{
		Market: 1, Code: "600000", StartDate: 20261124, EndDate: 20261126, Period: 7,
	})
	ex := NewExGetHistoryKLine(&GetHistoryKLineRequest{
		Market: 15, Code: "铜2612-C-2450", StartDate: 20261120, EndDate: 20261126, Period: 4,
	})
	for _, tc := range []struct {
		msg  *GetHistoryKLine
		want string
	}{
		{stock, "0c000000000114001400cd0f010036303030303004293501062935010700"},
		{ex, "0100000000013400340017240fcdad323631322d432d32343530000000000000000000000000000000000000000000000000000004000029350106293501"},
	} {
		if got := hex.EncodeToString(mustBuildRequest(t, tc.msg)); got != tc.want {
			t.Fatalf("request = %s, want %s", got, tc.want)
		}
	}
}

func TestHistoryKLineValidation(t *testing.T) {
	for _, tc := range []struct {
		code          string
		start, end    uint32
		period        uint16
		stockOK, exOK bool
	}{
		{"000001", 20240229, 20240229, 0, true, true},
		{"000001", 20260229, 20260301, 0, false, false},
		{"000001", 20260430, 20260431, 0, false, false},
		{"000001", 20260430, 20260429, 0, false, false},
		{"000001", 20260430, 20260430, 1, false, false},
		{"000001", 20260430, 20260430, 8, false, false},
		{"", 20260430, 20260430, 7, false, false},
		{"12\x003", 20260430, 20260430, 7, false, false},
		{"1234567", 20260430, 20260430, 4, false, true},
		{"铜", 20260430, 20260430, 4, false, true},
		{strings.Repeat("铜", 19) + "1", 20260430, 20260430, 4, false, true},
		{strings.Repeat("铜", 20), 20260430, 20260430, 4, false, false},
		{"\U0001F600", 20260430, 20260430, 4, false, false},
	} {
		req := &GetHistoryKLineRequest{Code: tc.code, StartDate: tc.start, EndDate: tc.end, Period: tc.period}
		for _, msg := range []*GetHistoryKLine{NewGetHistoryKLine(req), NewExGetHistoryKLine(req)} {
			valid := tc.stockOK
			if msg.extended {
				valid = tc.exOK
			}
			_, err := msg.BuildRequest()
			if (err == nil) != valid || (msg.Validate() == nil) != valid {
				t.Errorf("extended=%v req=%+v valid=%v err=%v", msg.extended, req, valid, err)
			}
		}
	}
}

// 用固定报文分别验证主站 5 分钟线和扩展站日线的解码结果。
func TestHistoryKLineParseResponse(t *testing.T) {
	for _, tc := range []struct {
		msg    *GetHistoryKLine
		data   string
		period uint16
		want   HistoryKLineBar
	}{
		{
			NewGetHistoryKLine(nil),
			"00002000000065b43f0271295c4571295c453d465b4552bc5b45ce857f513035e228cd03cf04",
			0,
			HistoryKLineBar{
				DateTime: time.Date(2026, 11, 25, 9, 35, 0, 0, time.Local), DateNum: 37729381,
				Open: float64(float32(3522.59)), High: float64(float32(3522.59)),
				Low: float64(float32(3508.39)), Close: float64(float32(3515.77)),
				Amount: float64(float32(68591345664)), Vol: 685913392, UpCount: 973, DownCount: 1231,
			},
		},
		{
			NewExGetHistoryKLine(nil),
			"2f49463236313200000000000000000000000000000000000000000000000000000000000000000004000100052935010030734500c0734500c06e4500006f45000000006d41010033637045",
			4,
			HistoryKLineBar{
				DateTime: time.Date(2026, 11, 25, 15, 0, 0, 0, time.Local), DateNum: 20261125,
				Open: 3891, High: 3900, Low: 3820, Close: 3824, Vol: 82285, Settle: float64(float32(3846.2)),
			},
		},
	} {
		data, err := hex.DecodeString(tc.data)
		if err != nil {
			t.Fatal(err)
		}
		if err := tc.msg.ParseResponse(&RespHeader{}, data); err != nil {
			t.Fatal(err)
		}
		if got := tc.msg.Response(); got.Period != tc.period || got.Count != 1 || len(got.List) != 1 || got.List[0] != tc.want {
			t.Errorf("response=%+v, want %+v", got, tc.want)
		}
	}
}

// 主站 2026-11-25 日线，四价与普通不复权日线交叉核对。
func TestHistoryKLineDailyPrices(t *testing.T) {
	for _, tc := range []struct {
		market   uint8
		code     string
		prices   [4]uint32
		vol      uint32
		up, down uint16
		want     [4]float64
		shares   uint64
	}{
		{0, "000001", [4]uint32{1229, 1247, 1213, 1240}, 166796660, 0, 1, [4]float64{12.29, 12.47, 12.13, 12.40}, 166796660},
		{1, "999999", [4]uint32{352259, 352634, 346865, 347647}, 472561427, 287, 2030, [4]float64{3522.59, 3526.34, 3468.65, 3476.47}, 472561427},
		{0, "159915", [4]uint32{2247, 2291, 2199, 2199}, 54509434, 45, 50020, [4]float64{2.247, 2.291, 2.199, 2.199}, 5450943400},
		{0, "123235", [4]uint32{1420120, 1444920, 1382720, 1394750}, 136766, 0, 1, [4]float64{142.012, 144.492, 138.272, 139.475}, 136766},
		{0, "000001", [4]uint32{math.Float32bits(12.5), math.Float32bits(13), math.Float32bits(12), math.Float32bits(12.25)}, 500, 0, 0, [4]float64{12.5, 13, 12, 12.25}, 500},
	} {
		data := make([]byte, 38)
		le := binary.LittleEndian
		le.PutUint16(data, 4)
		le.PutUint32(data[2:], 32)
		le.PutUint32(data[6:], 20261125)
		for i, v := range tc.prices {
			le.PutUint32(data[10+4*i:], v)
		}
		le.PutUint32(data[30:], tc.vol)
		le.PutUint16(data[34:], tc.up)
		le.PutUint16(data[36:], tc.down)
		msg := NewGetHistoryKLine(&GetHistoryKLineRequest{Market: tc.market, Code: tc.code})
		if err := msg.ParseResponse(&RespHeader{}, data); err != nil {
			t.Fatal(err)
		}
		b := msg.Response().List[0]
		if tc.down == 50020 && (b.RawVol != tc.vol || b.RawTail != uint32(tc.down)<<16|uint32(tc.up)) {
			t.Errorf("raw volume lost: %+v", b)
		}
		if [4]float64{b.Open, b.High, b.Low, b.Close} != tc.want || uint64(b.Vol) != tc.shares {
			t.Errorf("%s prices/volume %+v", tc.code, b)
		}
		if tc.code == "999999" {
			if b.UpCount != tc.up || b.DownCount != tc.down {
				t.Errorf("index counts %+v", b)
			}
		} else if b.UpCount != 0 || b.DownCount != 0 {
			t.Errorf("unexpected counts %+v", b)
		}
	}
}

func TestHistoryKLineResponseBounds(t *testing.T) {
	for _, msg := range []*GetHistoryKLine{NewGetHistoryKLine(nil), NewExGetHistoryKLine(nil)} {
		header, limit := 6, 1000
		if msg.extended {
			header, limit = 44, 1500
		}
		data := make([]byte, header+limit*32)
		if msg.extended {
			binary.LittleEndian.PutUint16(data[40:], 7)
			binary.LittleEndian.PutUint16(data[42:], uint16(limit))
		} else {
			binary.LittleEndian.PutUint16(data, 7)
			binary.LittleEndian.PutUint32(data[2:], uint32(limit*32))
		}
		const open = (2026-2004)<<11 | 1125 | (9*60+30)<<16
		binary.LittleEndian.PutUint32(data[header:], open)
		binary.LittleEndian.PutUint32(data[header+32:], open+1<<16)
		binary.LittleEndian.PutUint32(data[header+64:], (2026-2004)<<11|230|570<<16)
		binary.LittleEndian.PutUint32(data[len(data)-8:], math.MaxUint32)
		check := func(body []byte, count int) []HistoryKLineBar {
			t.Helper()
			if err := msg.ParseResponse(&RespHeader{}, body); err != nil {
				t.Fatal(err)
			}
			res := msg.Response()
			if int(res.Count) != count || len(res.List) != count {
				t.Fatalf("extended=%v count=%d len=%d want=%d", msg.extended, res.Count, len(res.List), count)
			}
			return res.List
		}
		bars := check(data, limit)
		if bars[0].DateTime.Format(time.DateTime) != "2026-11-25 09:30:00" || bars[1].DateTime.Format(time.TimeOnly) != "09:31:00" || bars[limit-1].Vol != math.MaxUint32 {
			t.Fatalf("unexpected history bars: %+v %+v %+v", bars[0], bars[1], bars[limit-1])
		}
		if !bars[2].DateTime.IsZero() || bars[2].DateNum == 0 {
			t.Fatalf("invalid date normalized or lost: %+v", bars[2])
		}
		check(data[:len(data)-1], limit-1)
		check(data[:header+31], 0)
		check(make([]byte, header+32), 0)
		check(nil, 0)
		if err := msg.ParseResponse(&RespHeader{}, data[:header-1]); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("short header err=%v", err)
		}
	}
}
