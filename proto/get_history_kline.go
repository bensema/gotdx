package proto

import (
	"encoding/binary"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/bensema/gotdx/types"
	"golang.org/x/text/encoding/simplifiedchinese"
)

// GetHistoryKLineRequest 按起止日期（YYYYMMDD，含两端）查询未复权原始 K 线。
type GetHistoryKLineRequest struct {
	Market    uint8
	Code      string // 主站最多 6 字节 ASCII，扩展站最多 39 字节 GBK。
	StartDate uint32
	EndDate   uint32
	Period    uint16 // 0 为 5 分钟，4 为日线，7 为 1 分钟。
}

// HistoryKLineBar 保存服务端的一根未复权 K 线，兼容主站定点日线和浮点报价。
type HistoryKLineBar struct {
	DateTime  time.Time // 日线取 15:00，无法解码时保留零值。
	DateNum   uint32    // 报文中的原始日期编号。
	Open      float64
	High      float64
	Low       float64
	Close     float64
	Amount    float64
	Vol       uint64
	RawVol    uint32  `json:",omitempty"` // 日线放大成交量时保留原始数量。
	RawTail   uint32  `json:",omitempty"` // 主站定点日线中的非指数尾字段。
	UpCount   uint16  // 主站指数上涨家数。
	DownCount uint16  // 主站指数下跌家数。
	Settle    float64 // 扩展市场结算价。
}

// GetHistoryKLineReply 保留应答周期和按服务端顺序返回的所有完整记录。
type GetHistoryKLineReply struct {
	Period uint16
	Count  uint16
	List   []HistoryKLineBar
}

// GetHistoryKLine 封装主站和扩展站的历史原始 K 线协议。
type GetHistoryKLine struct {
	request  GetHistoryKLineRequest
	extended bool
	reply    GetHistoryKLineReply
}

// NewGetHistoryKLine 创建主站历史原始 K 线请求，单次最多 1000 根。
func NewGetHistoryKLine(req *GetHistoryKLineRequest) *GetHistoryKLine {
	obj := &GetHistoryKLine{}
	if req != nil {
		obj.request = *req
	}
	return obj
}

// NewExGetHistoryKLine 创建扩展站历史原始 K 线请求，单次最多 1500 根。
func NewExGetHistoryKLine(req *GetHistoryKLineRequest) *GetHistoryKLine {
	obj := NewGetHistoryKLine(req)
	obj.extended = true
	return obj
}

// Validate 在连接服务端之前检查周期、日期范围和代码编码。
func (obj *GetHistoryKLine) Validate() error {
	_, err := obj.validatedCode()
	return err
}

func (obj *GetHistoryKLine) validatedCode() (string, error) {
	r := obj.request
	switch r.Period {
	case types.KLINE_TYPE_5MIN, types.KLINE_TYPE_DAILY, types.KLINE_TYPE_EXHQ_1MIN:
	default:
		return "", fmt.Errorf("unsupported history kline period %d", r.Period)
	}
	if _, err := parseYMD(r.StartDate); err != nil {
		return "", fmt.Errorf("history kline start date: %w", err)
	}
	if _, err := parseYMD(r.EndDate); err != nil {
		return "", fmt.Errorf("history kline end date: %w", err)
	}
	if r.StartDate > r.EndDate {
		return "", fmt.Errorf("history kline start date %d exceeds end date %d", r.StartDate, r.EndDate)
	}
	if strings.TrimSpace(r.Code) == "" || strings.ContainsRune(r.Code, 0) {
		return "", fmt.Errorf("invalid history kline code %q", r.Code)
	}
	if obj.extended {
		code, err := simplifiedchinese.GBK.NewEncoder().String(r.Code)
		if err != nil {
			return "", fmt.Errorf("encode history kline code as GBK: %w", err)
		}
		if len(code) > 39 {
			return "", fmt.Errorf("history kline code exceeds 39 GBK bytes")
		}
		return code, nil
	}
	if len(r.Code) > 6 || strings.ContainsFunc(r.Code, func(c rune) bool { return c > 127 }) {
		return "", fmt.Errorf("history kline code must fit in 6 ASCII bytes")
	}
	return r.Code, nil
}

// BuildRequest 按目标市场的定长布局编码请求，扩展站周期字段位于日期之前。
func (obj *GetHistoryKLine) BuildRequest() ([]byte, error) {
	code, err := obj.validatedCode()
	if err != nil {
		return nil, err
	}
	r := obj.request
	if obj.extended {
		var body [50]byte
		body[0] = r.Market
		copy(body[1:40], code)
		binary.LittleEndian.PutUint16(body[40:42], r.Period)
		binary.LittleEndian.PutUint32(body[42:46], r.StartDate)
		binary.LittleEndian.PutUint32(body[46:50], r.EndDate)
		return buildExRequest(KMSG_EXHISTORYKLINE, body[:])
	}
	var body [18]byte
	binary.LittleEndian.PutUint16(body[:2], uint16(r.Market))
	copy(body[2:8], code)
	binary.LittleEndian.PutUint32(body[8:12], r.StartDate)
	binary.LittleEndian.PutUint32(body[12:16], r.EndDate)
	binary.LittleEndian.PutUint16(body[16:18], r.Period)
	return buildGenericRequest(0x0c, 0, 1, KMSG_HISTORYKLINE, body[:])
}

// 主站定点日线的价格单位随证券品种而变，不能套用分钟线的浮点编码。
func historyDailyDivisor(market uint8, code string) float64 {
	switch types.Market(market) {
	case types.MarketSH:
		if strings.HasPrefix(code, "11") {
			return 10000
		}
		if strings.HasPrefix(code, "5") || strings.HasPrefix(code, "900") {
			return 1000
		}
	case types.MarketSZ:
		if strings.HasPrefix(code, "12") {
			return 10000
		}
		if strings.HasPrefix(code, "15") || strings.HasPrefix(code, "16") || strings.HasPrefix(code, "18") {
			return 1000
		}
	}
	return 100
}

// ParseResponse 以应答周期解码时间，每根 32 字节。主站头给出记录区字节数，
// 扩展站头给出根数。按声明范围取完整记录，保留首根，不额外补点。
func (obj *GetHistoryKLine) ParseResponse(_ *RespHeader, data []byte) error {
	const barSize = 32
	obj.reply = GetHistoryKLineReply{}
	if len(data) == 0 {
		return nil
	}
	var count int
	if obj.extended {
		if len(data) < 44 {
			return io.ErrUnexpectedEOF
		}
		obj.reply.Period = binary.LittleEndian.Uint16(data[40:42])
		count = int(binary.LittleEndian.Uint16(data[42:44]))
		data = data[44:]
	} else {
		if len(data) < 6 {
			return io.ErrUnexpectedEOF
		}
		obj.reply.Period = binary.LittleEndian.Uint16(data[:2])
		count = int(binary.LittleEndian.Uint32(data[2:6]) / barSize)
		data = data[6:]
	}
	count = min(count, len(data)/barSize)
	obj.reply.Count = uint16(count)
	obj.reply.List = make([]HistoryKLineBar, count)
	mainDaily := !obj.extended && obj.reply.Period == types.KLINE_TYPE_DAILY
	divisor := historyDailyDivisor(obj.request.Market, obj.request.Code)
	for i := range obj.reply.List {
		row := data[i*barSize:][:barSize]
		bar := &obj.reply.List[i]
		bar.DateNum = binary.LittleEndian.Uint32(row[:4])
		if obj.reply.Period == types.KLINE_TYPE_DAILY {
			if day, err := parseYMD(bar.DateNum); err == nil {
				bar.DateTime = day.Add(15 * time.Hour)
			}
		} else if dt, ok := decodeDateNum(obj.reply.Period, bar.DateNum, false); ok {
			bar.DateTime = dt
		}
		// 定点四价按 float32 解读时均为零或次正规数。保留正常浮点报文的原始精度。
		le := binary.LittleEndian
		fixed := mainDaily && (le.Uint32(row[4:])|le.Uint32(row[8:])|le.Uint32(row[12:])|le.Uint32(row[16:])) < 1<<23
		pos := 4
		if fixed {
			bar.Open = float64(le.Uint32(row[4:])) / divisor
			bar.High = float64(le.Uint32(row[8:])) / divisor
			bar.Low = float64(le.Uint32(row[12:])) / divisor
			bar.Close = float64(le.Uint32(row[16:])) / divisor
			pos = 20
		} else {
			bar.Open = getfloat32(row, &pos)
			bar.High = getfloat32(row, &pos)
			bar.Low = getfloat32(row, &pos)
			bar.Close = getfloat32(row, &pos)
		}
		bar.Amount = getfloat32(row, &pos)
		bar.Vol = uint64(le.Uint32(row[24:28]))
		if obj.extended {
			pos = 28
			bar.Settle = getfloat32(row, &pos)
		} else if fixed && (le.Uint32(row[28:]) == 1<<16 || le.Uint16(row[30:]) == 0xc364) {
			bar.RawTail = le.Uint32(row[28:])
			// 大成交量日线的 0xc364 标记对应百股单位，保留未放大的值供核对。
			if le.Uint16(row[30:]) == 0xc364 {
				bar.RawVol = uint32(bar.Vol)
				bar.Vol *= 100
			}
		} else {
			bar.UpCount = binary.LittleEndian.Uint16(row[28:30])
			bar.DownCount = binary.LittleEndian.Uint16(row[30:32])
		}
	}
	return nil
}

// Response 返回最近一次解码的历史原始 K 线。
func (obj *GetHistoryKLine) Response() *GetHistoryKLineReply {
	return &obj.reply
}
