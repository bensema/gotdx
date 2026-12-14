package gotdx

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"testing"
	"time"

	"github.com/bensema/gotdx/proto"
	"github.com/bensema/gotdx/types"
)

func TestNewKeepsMainAndExAddresses(t *testing.T) {
	client := New(
		WithTCPAddress("1.1.1.1:7709"),
		WithExTCPAddress("2.2.2.2:7727"),
	)

	if client.mode != clientModeMain {
		t.Fatalf("unexpected client mode: %d", client.mode)
	}
	if client.opt.TCPAddress != "1.1.1.1:7709" {
		t.Fatalf("unexpected main tcp address: %q", client.opt.TCPAddress)
	}
	if client.opt.ExTCPAddress != "2.2.2.2:7727" {
		t.Fatalf("unexpected ex tcp address: %q", client.opt.ExTCPAddress)
	}
}

func TestNewExUsesExAddressAsPrimary(t *testing.T) {
	client := NewEx(
		WithTCPAddress("1.1.1.1:7709"),
		WithExTCPAddress("2.2.2.2:7727"),
	)

	if client.mode != clientModeEx {
		t.Fatalf("unexpected client mode: %d", client.mode)
	}
	if client.opt.TCPAddress != "2.2.2.2:7727" {
		t.Fatalf("unexpected primary tcp address: %q", client.opt.TCPAddress)
	}
	if client.opt.ExTCPAddress != "2.2.2.2:7727" {
		t.Fatalf("unexpected ex tcp address: %q", client.opt.ExTCPAddress)
	}
}

func TestNewMACUsesMacAddressAsPrimary(t *testing.T) {
	client := NewMAC(
		WithMacTCPAddress("3.3.3.3:7709"),
		WithMacExTCPAddress("4.4.4.4:7727"),
	)

	if client.mode != clientModeMacMain {
		t.Fatalf("unexpected client mode: %d", client.mode)
	}
	if client.opt.TCPAddress != "3.3.3.3:7709" {
		t.Fatalf("unexpected primary tcp address: %q", client.opt.TCPAddress)
	}
	if client.opt.MacTCPAddress != "3.3.3.3:7709" {
		t.Fatalf("unexpected mac tcp address: %q", client.opt.MacTCPAddress)
	}
}

func TestNewMACExUsesMacExAddressAsPrimary(t *testing.T) {
	client := NewMACEx(
		WithMacTCPAddress("3.3.3.3:7709"),
		WithMacExTCPAddress("4.4.4.4:7727"),
	)

	if client.mode != clientModeMacEx {
		t.Fatalf("unexpected client mode: %d", client.mode)
	}
	if client.opt.TCPAddress != "4.4.4.4:7727" {
		t.Fatalf("unexpected primary tcp address: %q", client.opt.TCPAddress)
	}
	if client.opt.MacExTCPAddress != "4.4.4.4:7727" {
		t.Fatalf("unexpected mac ex tcp address: %q", client.opt.MacExTCPAddress)
	}
}

// 主站和 MAC 报价使用手，K 线使用股，财务接口的流通股本以万股返回。
func TestTurnoverFinanceUnits(t *testing.T) {
	addr, stop := fakeMACServer(t, func(method uint16, payload []byte) []byte {
		switch method {
		case proto.KMSG_CMD1:
			return fakeHello1Body()
		case proto.KMSG_FINANCEINFO:
			body := make([]byte, 256)
			body[0] = 1
			copy(body[3:9], "000001")
			binary.LittleEndian.PutUint32(body[9:13], math.Float32bits(1940568.5))
			return body
		}
		return nil
	})
	defer stop()
	c := New(WithTCPAddress(addr), WithTCPAddressPool(), WithPoolSize(1), WithTimeoutSec(2))
	if _, err := c.Connect(); err != nil {
		t.Fatal(err)
	}
	defer c.Disconnect()
	key := stockKey{Market: types.MarketSZ.Uint8(), Code: "000001"}
	shares := c.loadFloatSharesMap(c, []stockKey{key})
	quotes := []proto.SecurityQuote{{Market: key.Market, Code: key.Code, Vol: 1946068}}
	list := []proto.QuoteListItem{{Market: key.Market, Code: key.Code, Vol: 1946068}}
	profile := &proto.GetVolumeProfileReply{Vol: 1946068}
	bars := []proto.SecurityBar{{Vol: 194606880}}
	applyTurnoverToSecurityQuotes(quotes, shares)
	applyTurnoverToQuoteList(list, shares)
	applyTurnoverToVolumeProfile(profile, shares[key])
	applyTurnoverToBars(bars, shares[key])
	for name, got := range map[string]float64{
		"detail": quotes[0].Turnover, "list": list[0].Turnover,
		"profile": profile.Turnover, "bar": bars[0].Turnover,
	} {
		if got != 1.00 {
			t.Errorf("%s turnover = %.2f%%, want 1.00%%", name, got)
		}
	}
}

func TestApplyTurnoverHelpers(t *testing.T) {
	shares := map[stockKey]float64{
		{Market: types.MarketSZ.Uint8(), Code: "000001"}: 1000000,
	}

	quotes := []proto.SecurityQuote{{
		Market: types.MarketSZ.Uint8(),
		Code:   "000001",
		Vol:    12345,
	}}
	applyTurnoverToSecurityQuotes(quotes, shares)
	if quotes[0].Turnover != 123.45 {
		t.Fatalf("unexpected security quote turnover: %.2f", quotes[0].Turnover)
	}

	quoteList := []proto.QuoteListItem{{
		Market: types.MarketSZ.Uint8(),
		Code:   "000001",
		Vol:    23456,
	}}
	applyTurnoverToQuoteList(quoteList, shares)
	if quoteList[0].Turnover != 234.56 {
		t.Fatalf("unexpected quote list turnover: %.2f", quoteList[0].Turnover)
	}

	bars := []proto.SecurityBar{{Vol: 12345}}
	applyTurnoverToBars(bars, 1000000)
	if bars[0].Turnover != 1.23 {
		t.Fatalf("unexpected bar turnover: %.2f", bars[0].Turnover)
	}

	reply := &proto.GetVolumeProfileReply{
		Market: types.MarketSZ.Uint8(),
		Code:   "000001",
		Vol:    34567,
	}
	applyTurnoverToVolumeProfile(reply, 1000000)
	if reply.Turnover != 345.67 {
		t.Fatalf("unexpected volume profile turnover: %.2f", reply.Turnover)
	}
}

func TestApplyDecimalPointToQuotes(t *testing.T) {
	decimals := map[stockKey]int8{{Market: types.MarketSZ.Uint8(), Code: "000001"}: 3}
	quotes := []proto.SecurityQuote{{
		Market:    types.MarketSZ.Uint8(),
		Code:      "000001",
		Close:     12.34,
		Price:     12.34,
		PreClose:  12.30,
		Open:      12.31,
		High:      12.50,
		Low:       12.20,
		NegPrice:  12.10,
		BidLevels: []proto.Level{{Price: 12.33}},
		AskLevels: []proto.Level{{Price: 12.35}},
		Bid1:      12.33,
		Ask1:      12.35,
	}}
	applyDecimalPointToSecurityQuotes(quotes, decimals)
	if quotes[0].Close != 1.234 || quotes[0].BidLevels[0].Price != 1.233 || quotes[0].Ask1 != 1.235 {
		t.Fatalf("unexpected adjusted security quote: %+v", quotes[0])
	}

	zeroDecimal := []proto.QuoteListItem{{Market: types.MarketSH.Uint8(), Code: "000001", Close: 12.34}}
	applyDecimalPointToQuoteList(zeroDecimal, map[stockKey]int8{{Market: types.MarketSH.Uint8(), Code: "000001"}: 0})
	if zeroDecimal[0].Close != 1234 {
		t.Fatalf("unexpected zero decimal adjustment: %+v", zeroDecimal[0])
	}

	items := []proto.QuoteListItem{{
		Market:    types.MarketSZ.Uint8(),
		Code:      "000001",
		Close:     12.34,
		PreClose:  12.30,
		Open:      12.31,
		High:      12.50,
		Low:       12.20,
		NegPrice:  12.10,
		BidLevels: []proto.Level{{Price: 12.33}},
		AskLevels: []proto.Level{{Price: 12.35}},
	}}
	applyDecimalPointToQuoteList(items, decimals)
	if items[0].Close != 1.234 || items[0].BidLevels[0].Price != 1.233 {
		t.Fatalf("unexpected adjusted quote list item: %+v", items[0])
	}
}

func TestApplyMACSymbolBarTurnover(t *testing.T) {
	items := []proto.MACSymbolBar{{Vol: 500000, FloatShares: 1000}}
	applyMACSymbolBarTurnover(items)
	if items[0].Turnover != 5 {
		t.Fatalf("unexpected mac symbol bar turnover: %.2f", items[0].Turnover)
	}
}

func TestRound2(t *testing.T) {
	if got := round2(1.235); got != 1.24 {
		t.Fatalf("unexpected rounded value: %.2f", got)
	}
}

func TestBuild930SecurityBarPopulatesYMDFields(t *testing.T) {
	day := time.Date(2026, 10, 16, 9, 31, 0, 0, time.Local)
	ref := proto.SecurityBar{
		Year:     day.Year(),
		Month:    int(day.Month()),
		Day:      day.Day(),
		Hour:     9,
		Minute:   31,
		DateTime: day,
		PreClose: 10.0,
		Open:     10.2,
		Close:    10.3,
	}

	bar := build930SecurityBar(ref, 10.1, 25)
	if bar.Year != 2026 || bar.Month != 10 || bar.Day != 16 || bar.Hour != 9 || bar.Minute != 30 {
		t.Fatalf("unexpected wall-clock fields: %04d-%02d-%02d %02d:%02d", bar.Year, bar.Month, bar.Day, bar.Hour, bar.Minute)
	}
	if !bar.DateTime.Equal(time.Date(2026, 10, 16, 9, 30, 0, 0, time.Local)) {
		t.Fatalf("unexpected datetime: %v", bar.DateTime)
	}
	if bar.Open != 10.1 || bar.High != 10.1 || bar.Low != 10.1 || bar.Close != 10.1 {
		t.Fatalf("unexpected OHLC: %+v", bar)
	}
	if bar.PreClose != 10.0 || bar.Vol != 2500 || bar.Amount != 25250 {
		t.Fatalf("unexpected volume/amount/preclose: %+v", bar)
	}
	if _, err := json.Marshal(bar); err != nil {
		t.Fatalf("marshal synthetic 09:30 bar failed: %v", err)
	}
}
