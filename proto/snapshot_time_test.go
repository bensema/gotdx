package proto

import (
	"encoding/hex"
	"testing"
)

// 同一主站的 0x054B 和 0x054C 首条记录相同。用独立的 0x0547 核对秒数。
func TestQuoteListSnapshotTimes(t *testing.T) {
	decode := func(s string) []byte {
		t.Helper()
		b, err := hex.DecodeString(s)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	data := decode("00000100003030303030314612ac120e0a0c4a95abcf0eec1294c7ed01a0ee0168dc0a4fa39b8601b2ab670095" +
		"ae180001972ca20fd613f9ff040000488b4b110000000000000000000000a8a3423ff09e92be00000000000000" +
		"00000000000000000000000000000000004612")
	encrypted := decode("929393a3a3a3a3a3a2d5813f819d999fd973c591931b489707547e92337d92fb4f99dc300815922138f493045c" +
		"6092939204bf319cd2912bb63cb6d1903b8631b1d0973f9c26b0d79638b831bb4580cf169193939393937f817f" +
		"8193937f817f8193937f817f8193937f817f8193937f817f8193937f817f819393")
	ref := NewGetQuotesEncrypt(nil)
	if err := ref.ParseResponse(&RespHeader{}, encrypted); err != nil {
		t.Fatal(err)
	}
	q := ref.Response().List[0]
	if q.Code != "000001" || q.Time != "15:33:12" {
		t.Fatalf("reference = %s %s", q.Code, q.Time)
	}
	batch, sorted := NewGetQuotes(nil), NewGetQuotesList(nil)
	if err := batch.ParseResponse(&RespHeader{}, data); err != nil {
		t.Fatal(err)
	}
	if err := sorted.ParseResponse(&RespHeader{}, data); err != nil {
		t.Fatal(err)
	}
	for _, rows := range [][]QuoteListItem{batch.Response().List, sorted.Response().List} {
		if len(rows) != 1 || rows[0].Code != q.Code || rows[0].ServerTime != q.Time+".000" {
			t.Errorf("snapshot = %+v", rows)
		}
	}
}

// 四只证券同一份 0x053e 收盘后报文，预期更新时间与独立的 0x0547 时间字段核对。
func TestPostCloseSnapshotTimes(t *testing.T) {
	data, err := hex.DecodeString(
		"01290400003030303030314612ac120e0a0c4a95abcf0eec1294c7ed01a0ee0168dc0a4fa39b8601b2ab670095ae" +
			"180001972ca20f4102b825af254203a815a2224304ac0fb5234405ab2ba228d61300000000f9ff46120136303030" +
			"3030b510ba0f140d1247a7c6cb0efa0fbdd951a1d9017c2d234e88d02fb58922009da8050001a00994034102a41d" +
			"b1174203b320860a4304a923a5194405b517b602d603000000000000b51001363030353139980fbce5129c03e007" +
			"b10fe70aadf3b80efce51298af03be0d11137e4fb2ec01a7c20100858247000a8e01014e100205551301045e1408" +
			"9301cd01280803561000000000feff980f003330303033332f0fb9b502d102c0018802ff018888cd0ea8289bdb05" +
			"850c686c5d4e99d102828a0300b1ab064100012742010115430202054405090c45061506160c000000000f002f0f")
	if err != nil {
		t.Fatal(err)
	}
	msg := NewGetSecurityQuotes(nil)
	if err := msg.ParseResponse(&RespHeader{}, data); err != nil {
		t.Fatal(err)
	}
	want := []struct{ code, updated string }{
		{"000001", "15:33:12.000"}, {"600000", "15:30:00.000"},
		{"600519", "15:30:02.000"}, {"300033", "15:33:12.000"},
	}
	if len(msg.Response().List) != len(want) {
		t.Fatalf("quote count = %d", len(msg.Response().List))
	}
	for i, q := range msg.Response().List {
		if q.Code != want[i].code || q.ServerTime != want[i].updated {
			t.Errorf("row %d: got %s %s, want %+v", i, q.Code, q.ServerTime, want[i])
		}
	}
}
