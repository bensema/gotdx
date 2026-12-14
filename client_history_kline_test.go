package gotdx

import (
	"encoding/binary"
	"strings"
	"testing"
	"time"

	"github.com/bensema/gotdx/proto"
	"github.com/bensema/gotdx/types"
)

func TestHistoryKLineMaxDays(t *testing.T) {
	for period, want := range map[uint16]int{0: 20, 4: 1000, 7: 4, 8: 4} {
		if got, err := StockHistoryKLineMaxDays(period); err != nil || got != want {
			t.Errorf("stock period %d: got %d, %v, want %d", period, got, err, want)
		}
	}
	for _, tc := range []struct {
		market    uint8
		five, one int
	}{
		{types.ExCategoryHKMainBoard, 22, 4},
		{types.ExCategoryUSStock, 19, 3},
		{types.ExCategoryCFFEXFutures, 31, 6},
		{types.ExCategorySHFutures, 13, 2},
		{types.ExCategoryGZFutures, 33, 6},
		{types.ExCategoryHKFinancialFutures, 7, 1},
		{types.ExCategoryCOMEXFutures, 5, 1},
		{types.ExCategoryMoneyMarket, 10, 2},
		{types.ExCategoryBasicFX, 5, 1},
		{types.ExCategoryGEStock, 14, 2},
		{types.ExCategorySGStock, 17, 3},
		{types.ExCategoryDLFutures, 21, 4},
		{255, 13, 2},
	} {
		for period, want := range map[uint16]int{0: tc.five, 4: 1500, 7: tc.one, 8: tc.one} {
			if got, err := GoodsHistoryKLineMaxDays(tc.market, period); err != nil || got != want {
				t.Errorf("market %d period %d: got %d, %v, want %d", tc.market, period, got, err, want)
			}
		}
	}
	if _, err := StockHistoryKLineMaxDays(types.KLINE_TYPE_WEEKLY); err == nil {
		t.Error("unexpected support for weekly bars")
	}
	if _, err := GoodsHistoryKLineMaxDays(types.ExCategoryHKMainBoard, types.KLINE_TYPE_30MIN); err == nil {
		t.Error("unexpected support for 30 minute bars")
	}
}

func TestHistoryKLineDates(t *testing.T) {
	for _, tc := range []struct {
		start, end  uint32
		days, limit int
		want        uint32
	}{
		{0, 20261126, 0, 20, 20261030},
		{0, 20261126, 0, 22, 20261028},
		{0, 20261126, 10, 4, 20261123},
		{0, 20261129, 50, 4, 20261124},
		{0, 20261128, 1, 4, 20261127},
		{0, 20261123, 2, 4, 20261120},
		{0, 20240301, 2, 4, 20240229},
		{20240101, 20261126, 0, 4, 20240101},
	} {
		start, end, err := historyKLineDates(tc.start, tc.end, tc.days, tc.limit)
		if err != nil || start != tc.want || end != tc.end {
			t.Errorf("%+v: got [%d, %d], %v", tc, start, end, err)
		}
	}
	before := historyKLineYMD(time.Now())
	_, end, err := historyKLineDates(0, 0, 0, 20)
	if err != nil || (end != before && end != historyKLineYMD(time.Now())) {
		t.Errorf("unexpected default end date %d, %v", end, err)
	}
}

func TestHistoryKLineValidationBeforeConnect(t *testing.T) {
	client := NewMAC(WithMacTCPAddress("127.0.0.1:0"), WithMacTCPAddressPool(),
		WithExTCPAddress("127.0.0.1:0"), WithExTCPAddressPool())
	defer client.Disconnect()
	for _, query := range []func(uint8, string, uint16, uint32, uint32, int) ([]proto.HistoryKLineBar, error){
		client.StockHistoryKLine, client.GoodsHistoryKLine,
	} {
		for _, tc := range []struct {
			period     uint16
			start, end uint32
			days       int
		}{
			{0, 20261120, 20261126, 5},
			{0, 20261126, 20261120, 0},
			{0, 20260229, 20261120, 0},
			{0, 0, 20260229, 0},
			{0, 0, 20261126, -1},
			{1, 0, 20261126, 0},
		} {
			if _, err := query(0, "000001", tc.period, tc.start, tc.end, tc.days); err == nil {
				t.Errorf("unexpected success for %+v", tc)
			}
		}
		if _, err := query(0, strings.Repeat("x", 40), 0, 0, 20261126, 0); err == nil {
			t.Error("accepted overlong code")
		}
	}
	if client.main != nil || client.ex != nil {
		t.Fatal("invalid input attempted to open a connection")
	}
}

func TestHistoryKLineRoutesAndRetainsFirstBar(t *testing.T) {
	le := binary.LittleEndian
	main, closeMain := fakeMACServer(t, func(method uint16, p []byte) []byte {
		if method == proto.KMSG_CMD1 {
			return fakeHello1Body()
		}
		if method != 0x0fcd || len(p) != 18 || le.Uint16(p[16:]) != 7 ||
			le.Uint32(p[8:]) != 20261123 || le.Uint32(p[12:]) != 20261126 {
			t.Errorf("unexpected main request %x: %x", method, p)
			return nil
		}
		body := make([]byte, 6+32)
		le.PutUint16(body, 7)
		le.PutUint32(body[2:], 32)
		le.PutUint32(body[6:], (2026-2004)<<11|1123|(9*60+31)<<16)
		return body
	})
	defer closeMain()
	ex, closeEx := fakeMACServer(t, func(method uint16, p []byte) []byte {
		if method == proto.KMSG_EXLOGIN {
			return make([]byte, 299)
		}
		if method != 0x2417 || len(p) != 50 || p[0] != 31 || le.Uint16(p[40:]) != 0 ||
			le.Uint32(p[42:]) != 20261028 || le.Uint32(p[46:]) != 20261126 {
			t.Errorf("unexpected extended request %x: %x", method, p)
			return nil
		}
		body := make([]byte, 44+32)
		copy(body, p[:42])
		le.PutUint16(body[42:], 1)
		le.PutUint32(body[44:], (2026-2004)<<11|1028|(9*60+35)<<16)
		return body
	})
	defer closeEx()

	client := New(WithTCPAddress(main), WithTCPAddressPool(), WithExTCPAddress(ex), WithExTCPAddressPool(),
		WithPoolSize(1), WithTimeoutSec(2))
	defer client.Disconnect()
	bars, err := client.StockHistoryKLine(0, "000001", types.KLINE_TYPE_1MIN, 0, 20261126, 10)
	if err != nil || len(bars) != 1 || bars[0].DateTime.Format(time.DateTime) != "2026-11-23 09:31:00" {
		t.Fatalf("raw stock bars count=%d first=%v, %v", len(bars), bars[:min(1, len(bars))], err)
	}
	bars, err = client.GoodsHistoryKLine(31, "00700", types.KLINE_TYPE_5MIN, 0, 20261126, 0)
	if err != nil || len(bars) != 1 || bars[0].DateTime.Format(time.DateTime) != "2026-10-28 09:35:00" {
		t.Fatalf("raw extended bars count=%d first=%v, %v", len(bars), bars[:min(1, len(bars))], err)
	}
}
