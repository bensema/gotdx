package gotdx

import "fmt"

// DecodeMACStockTagFlags 按位号顺序解读 MACFieldStockTagFlags 的已知股票标签。
func DecodeMACStockTagFlags(flags uint32) []string {
	var labels []string
	for _, tag := range [...]struct {
		mask  uint32
		label string
	}{
		{1 << 0, "沪深港通大盘"},
		{1 << 1, "融资融券"},
		{1 << 2, "沪港通"},
		{1 << 3, "深港通"},
		{1 << 14, "含GDR"},
		{1 << 15, "沪深港通小盘"},
		{1 << 17, "沪深港通中盘"},
		{1 << 20, "ST/*ST"},
	} {
		if flags&tag.mask != 0 {
			labels = append(labels, tag.label)
		}
	}
	return labels
}

// MACRecentIndicator 表示 MACFieldRecentIndicator（0x7d）的近日指标提示。
// 动态行情中的原始值为浮点数，内容为整数编码。
type MACRecentIndicator int32

// 近日指标提示编码。
const (
	MACIndicatorMACDGolden     MACRecentIndicator = 1
	MACIndicatorMACDDeath      MACRecentIndicator = 2
	MACIndicatorEXPMAGolden    MACRecentIndicator = 5
	MACIndicatorEXPMADeath     MACRecentIndicator = 6
	MACIndicatorKDJGolden      MACRecentIndicator = 10
	MACIndicatorKDJDeath       MACRecentIndicator = 11
	MACIndicatorBOLLUp         MACRecentIndicator = 20
	MACIndicatorBOLLDown       MACRecentIndicator = 21
	MACIndicatorBullArrange    MACRecentIndicator = 31
	MACIndicatorBearArrange    MACRecentIndicator = 32
	MACIndicatorMAConverge     MACRecentIndicator = 33
	MACIndicatorBreakUp        MACRecentIndicator = 50
	MACIndicatorBreakDown      MACRecentIndicator = 51
	MACIndicatorPlatform       MACRecentIndicator = 52
	MACIndicatorBottomReversal MACRecentIndicator = 60
	MACIndicatorHighRetreat    MACRecentIndicator = 61
	MACIndicatorSurgeUp        MACRecentIndicator = 70
	MACIndicatorSurgeDown      MACRecentIndicator = 71
	MACIndicatorPriceVolUp     MACRecentIndicator = 80
	MACIndicatorPriceVolDown   MACRecentIndicator = 81
	MACIndicatorMildUp         MACRecentIndicator = 90
	MACIndicatorMildDown       MACRecentIndicator = 91
	MACIndicatorPhaseSurge     MACRecentIndicator = 92
	MACIndicatorPhaseShrink    MACRecentIndicator = 93
	MACIndicatorTopSurge       MACRecentIndicator = 94
	MACIndicatorTopShrink      MACRecentIndicator = 95
	MACIndicatorBottomShrink   MACRecentIndicator = 97
)

var macRecentIndicators = map[MACRecentIndicator]struct {
	name, polarity string
}{
	MACIndicatorMACDGolden:     {"MACD金叉", "多头"},
	MACIndicatorMACDDeath:      {"MACD死叉", "空头"},
	MACIndicatorEXPMAGolden:    {"EXPMA金叉", "多头"},
	MACIndicatorEXPMADeath:     {"EXPMA死叉", "空头"},
	MACIndicatorKDJGolden:      {"KDJ金叉", "多头"},
	MACIndicatorKDJDeath:       {"KDJ死叉", "空头"},
	MACIndicatorBOLLUp:         {"上穿BOLL上轨", "多头"},
	MACIndicatorBOLLDown:       {"跌破BOLL下轨", "空头"},
	MACIndicatorBullArrange:    {"多头排列", "多头"},
	MACIndicatorBearArrange:    {"空头排列", "空头"},
	MACIndicatorMAConverge:     {"均线粘合", "多头"},
	MACIndicatorBreakUp:        {"向上突破平台", "多头"},
	MACIndicatorBreakDown:      {"向下突破平台", "空头"},
	MACIndicatorPlatform:       {"平台整理", "中性"},
	MACIndicatorBottomReversal: {"底部反转", "多头"},
	MACIndicatorHighRetreat:    {"高位回落", "空头"},
	MACIndicatorSurgeUp:        {"放量上攻", "多头"},
	MACIndicatorSurgeDown:      {"放量下挫", "空头"},
	MACIndicatorPriceVolUp:     {"价量齐升", "多头"},
	MACIndicatorPriceVolDown:   {"价量齐跌", "空头"},
	MACIndicatorMildUp:         {"温和放量上攻", "多头"},
	MACIndicatorMildDown:       {"温和放量下跌", "空头"},
	MACIndicatorPhaseSurge:     {"阶段放量", "多头"},
	MACIndicatorPhaseShrink:    {"阶段缩量", "空头"},
	MACIndicatorTopSurge:       {"顶部放量", "空头"},
	MACIndicatorTopShrink:      {"顶部缩量", "空头"},
	MACIndicatorBottomShrink:   {"底部缩量", "多头"},
}

// DisplayName 返回指标中文名称，未知编码保留原值。
func (i MACRecentIndicator) DisplayName() string {
	if info, ok := macRecentIndicators[i]; ok {
		return info.name
	}
	return fmt.Sprintf("未知(%d)", i)
}

// Polarity 返回多头、空头或中性，未知编码按中性处理。
func (i MACRecentIndicator) Polarity() string {
	if info, ok := macRecentIndicators[i]; ok {
		return info.polarity
	}
	return "中性"
}

// IsBull 判断指标是否属于多头信号。
func (i MACRecentIndicator) IsBull() bool { return i.Polarity() == "多头" }

// IsBear 判断指标是否属于空头信号。
func (i MACRecentIndicator) IsBear() bool { return i.Polarity() == "空头" }

// MACChangeUpType 表示 MACFieldChangeUpType（0x8d）的涨跌停封板状态。
type MACChangeUpType int32

// 涨跌停封板状态编码。
const (
	MACChangeUpNone          MACChangeUpType = 0
	MACChangeUpOnePriceDown  MACChangeUpType = 3
	MACChangeUpInvertedTDown MACChangeUpType = 4
	MACChangeUpTurnoverDown  MACChangeUpType = 5
	MACChangeUpVolatile      MACChangeUpType = 7
	MACChangeUpRush          MACChangeUpType = 8
	MACChangeUpBroken        MACChangeUpType = 9
	MACChangeUpNearDown      MACChangeUpType = 15
	MACChangeUpShakeout      MACChangeUpType = 19
	MACChangeUpOnePrice      MACChangeUpType = 21
	MACChangeUpT             MACChangeUpType = 22
	MACChangeUpTurnover      MACChangeUpType = 23
	MACChangeUpNearUp        MACChangeUpType = 24
	MACChangeUpFactory       MACChangeUpType = 25
	MACChangeUpDownToUp      MACChangeUpType = 32
	MACChangeUpUpToDown      MACChangeUpType = 33
	MACChangeUpResealed      MACChangeUpType = 41
)

var macChangeUpNames = map[MACChangeUpType]string{
	MACChangeUpNone:          "无",
	MACChangeUpOnePriceDown:  "一字跌停",
	MACChangeUpInvertedTDown: "倒T跌停",
	MACChangeUpTurnoverDown:  "换手跌停",
	MACChangeUpVolatile:      "大幅波动",
	MACChangeUpRush:          "冲涨停",
	MACChangeUpBroken:        "炸板",
	MACChangeUpNearDown:      "近跌停",
	MACChangeUpShakeout:      "拉洗板",
	MACChangeUpOnePrice:      "一字板",
	MACChangeUpT:             "T字板",
	MACChangeUpTurnover:      "换手板",
	MACChangeUpNearUp:        "近涨停",
	MACChangeUpFactory:       "厂字板",
	MACChangeUpDownToUp:      "地天板",
	MACChangeUpUpToDown:      "天地板",
	MACChangeUpResealed:      "回封板",
}

// DisplayName 返回封板状态的中文名称，未知编码保留原值。
func (c MACChangeUpType) DisplayName() string {
	if name, ok := macChangeUpNames[c]; ok {
		return name
	}
	return fmt.Sprintf("未知(%d)", c)
}

// IsSealedUp 判断是否最终封死涨停。
func (c MACChangeUpType) IsSealedUp() bool {
	switch c {
	case MACChangeUpOnePrice, MACChangeUpT, MACChangeUpTurnover, MACChangeUpFactory,
		MACChangeUpDownToUp, MACChangeUpResealed:
		return true
	}
	return false
}

// IsSealedDown 判断是否最终封死跌停。
func (c MACChangeUpType) IsSealedDown() bool {
	switch c {
	case MACChangeUpOnePriceDown, MACChangeUpInvertedTDown, MACChangeUpTurnoverDown, MACChangeUpUpToDown:
		return true
	}
	return false
}

// HasTouchedUp 判断是否属于触碰涨停的状态，包含近涨停和地天板，不含天地板。
func (c MACChangeUpType) HasTouchedUp() bool {
	return c.IsSealedUp() || c == MACChangeUpRush || c == MACChangeUpBroken || c == MACChangeUpNearUp
}

// HasTouchedDown 判断是否属于触碰跌停的状态，包含近跌停和天地板，不含地天板。
func (c MACChangeUpType) HasTouchedDown() bool {
	return c.IsSealedDown() || c == MACChangeUpNearDown
}
