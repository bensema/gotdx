package gotdx

import (
	"slices"
	"testing"
)

func TestDecodeMACStockTagFlags(t *testing.T) {
	if got := DecodeMACStockTagFlags(1 << 31); len(got) != 0 {
		t.Fatalf("unknown flag: %v", got)
	}
	want := []string{"沪深港通大盘", "融资融券", "沪港通", "深港通", "含GDR", "沪深港通小盘", "沪深港通中盘", "ST/*ST"}
	if got := DecodeMACStockTagFlags(0x12c00f); !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestMACRecentIndicator(t *testing.T) {
	for _, tc := range []struct {
		code           MACRecentIndicator
		name, polarity string
	}{
		{1, "MACD金叉", "多头"},
		{2, "MACD死叉", "空头"},
		{5, "EXPMA金叉", "多头"},
		{6, "EXPMA死叉", "空头"},
		{10, "KDJ金叉", "多头"},
		{11, "KDJ死叉", "空头"},
		{20, "上穿BOLL上轨", "多头"},
		{21, "跌破BOLL下轨", "空头"},
		{31, "多头排列", "多头"},
		{32, "空头排列", "空头"},
		{33, "均线粘合", "多头"},
		{50, "向上突破平台", "多头"},
		{51, "向下突破平台", "空头"},
		{52, "平台整理", "中性"},
		{60, "底部反转", "多头"},
		{61, "高位回落", "空头"},
		{70, "放量上攻", "多头"},
		{71, "放量下挫", "空头"},
		{80, "价量齐升", "多头"},
		{81, "价量齐跌", "空头"},
		{90, "温和放量上攻", "多头"},
		{91, "温和放量下跌", "空头"},
		{92, "阶段放量", "多头"},
		{93, "阶段缩量", "空头"},
		{94, "顶部放量", "空头"},
		{95, "顶部缩量", "空头"},
		{97, "底部缩量", "多头"},
		{0, "未知(0)", "中性"},
		{257, "未知(257)", "中性"},
	} {
		i := tc.code
		if i.DisplayName() != tc.name || i.Polarity() != tc.polarity ||
			i.IsBull() != (tc.polarity == "多头") || i.IsBear() != (tc.polarity == "空头") {
			t.Errorf("indicator %d: got %s %s (bull=%t bear=%t), want %s %s",
				i, i.DisplayName(), i.Polarity(), i.IsBull(), i.IsBear(), tc.name, tc.polarity)
		}
	}
}

func TestMACChangeUpType(t *testing.T) {
	for _, tc := range []struct {
		code                                         MACChangeUpType
		name                                         string
		sealedUp, sealedDown, touchedUp, touchedDown bool
	}{
		{0, "无", false, false, false, false},
		{3, "一字跌停", false, true, false, true},
		{4, "倒T跌停", false, true, false, true},
		{5, "换手跌停", false, true, false, true},
		{7, "大幅波动", false, false, false, false},
		{8, "冲涨停", false, false, true, false},
		{9, "炸板", false, false, true, false},
		{15, "近跌停", false, false, false, true},
		{19, "拉洗板", false, false, false, false},
		{21, "一字板", true, false, true, false},
		{22, "T字板", true, false, true, false},
		{23, "换手板", true, false, true, false},
		{24, "近涨停", false, false, true, false},
		{25, "厂字板", true, false, true, false},
		{32, "地天板", true, false, true, false},
		{33, "天地板", false, true, false, true},
		{41, "回封板", true, false, true, false},
		{-1, "未知(-1)", false, false, false, false},
		{259, "未知(259)", false, false, false, false},
	} {
		c := tc.code
		if c.DisplayName() != tc.name ||
			c.IsSealedUp() != tc.sealedUp || c.IsSealedDown() != tc.sealedDown ||
			c.HasTouchedUp() != tc.touchedUp || c.HasTouchedDown() != tc.touchedDown {
			t.Errorf("change_up_type %d: got %s sealed=(%t,%t) touched=(%t,%t), want %+v",
				c, c.DisplayName(), c.IsSealedUp(), c.IsSealedDown(), c.HasTouchedUp(), c.HasTouchedDown(), tc)
		}
	}
}
