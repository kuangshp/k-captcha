package captcha

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"time"
	"unicode"

	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
)

// Config 配置一个可被多个请求并发复用的验证码客户端；零值采用默认设置。
type Config struct {
	Store  Store         // 外部存储；nil 使用本客户端独立的 MemoryStore。
	TTL    time.Duration // 挑战有效期，默认 2 分钟；负值无效。
	Prefix string        // 存储键前缀，默认 k-captcha；共用 Redis 时可按应用区分。
	Text   TextConfig    // 字母数字验证码配置。
	Slide  SlideConfig   // 滑块拼图配置。
	Click  ClickConfig   // 文字点选配置。
}

// Client 复用已解析字体、配置和存储；初始化后可并发调用六个生成与验证方法。
type Client struct {
	store     Store          // 挑战存储，不包含业务数据库依赖。
	ttl       time.Duration  // 每个挑战的有效期。
	prefix    string         // 应用隔离前缀。
	text      TextConfig     // 已校验的字母数字配置。
	slide     SlideConfig    // 已校验的滑块配置。
	click     ClickConfig    // 已校验的点选配置。
	textFont  *opentype.Font // 只读英文字体，绘制时单独创建 Face。
	clickFont *opentype.Font // 只读中文字体，绘制时单独创建 Face。
}

// Point 使用生成图片的原始像素坐标，前端须先还原缩放比例再提交。
type Point struct {
	X float64 `json:"x"` // 原图横坐标；滑块为拼图外接矩形左边缘。
	Y float64 `json:"y"` // 原图纵坐标；滑块为拼图外接矩形上边缘。
}

type rectangle struct {
	MinX float64 // 命中区域左边缘，原图像素。
	MinY float64 // 命中区域上边缘，原图像素。
	MaxX float64 // 命中区域右边缘，原图像素。
	MaxY float64 // 命中区域下边缘，原图像素。
}

type storedChallenge struct {
	Kind          string      // 挑战类型，防止不同验证方法混用。
	Answer        string      // 文本答案，仅写入服务端存储。
	CaseSensitive bool        // 文本答案是否区分大小写。
	Position      Point       // 滑块正确位置，仅写入服务端存储。
	Tolerance     float64     // 该挑战生成时的坐标容差，支持跨实例验证。
	Targets       []rectangle // 点选目标区域，按要求的点击顺序排列。
	Width         int         // 原图宽度，用于校验点选坐标范围。
	Height        int         // 原图高度，用于校验点选坐标范围。
}

// New 创建验证码客户端，校验配置并解析内嵌或外部字体；不会修改全局状态。
func New(config Config) (*Client, error) {
	if config.TTL == 0 {
		config.TTL = 2 * time.Minute
	}
	if config.TTL < 0 {
		return nil, errors.New("captcha: TTL must be positive")
	}
	if config.Prefix == "" {
		config.Prefix = "k-captcha"
	}
	if config.Store == nil {
		config.Store = NewMemoryStore()
	}
	if err := config.Text.defaults(); err != nil {
		return nil, err
	}
	if err := config.Slide.defaults(); err != nil {
		return nil, err
	}
	if err := config.Click.defaults(); err != nil {
		return nil, err
	}
	textData := config.Text.FontData
	if len(textData) == 0 {
		textData = goregular.TTF
	}
	textFont, err := parseFont(textData, config.Text.Alphabet)
	if err != nil {
		return nil, fmt.Errorf("captcha: text font: %w", err)
	}
	clickData := config.Click.FontData
	if len(clickData) == 0 {
		clickData = chineseFont
	}
	clickFont, err := parseFont(clickData, config.Click.Characters)
	if err != nil {
		return nil, fmt.Errorf("captcha: click font: %w", err)
	}
	// 自定义背景复制为当前客户端私有数据，避免生成时读写调用方的图像。
	config.Slide.Backgrounds = copyBackgrounds(config.Slide.Backgrounds)
	config.Click.Backgrounds = copyBackgrounds(config.Click.Backgrounds)
	return &Client{
		store: config.Store, ttl: config.TTL, prefix: config.Prefix,
		text: config.Text, slide: config.Slide, click: config.Click,
		textFont: textFont, clickFont: clickFont,
	}, nil
}

// parseFont 在初始化边界检查完整题库，防止缺字生成空白题图。
func parseFont(data []byte, alphabet string) (*opentype.Font, error) {
	f, err := opentype.Parse(append([]byte(nil), data...))
	if err != nil {
		return nil, err
	}
	if err := fontSupports(f, alphabet); err != nil {
		return nil, err
	}
	return f, nil
}

// fontSupports 检查已解析字体的题库覆盖范围，单次换字时不重复解析客户端字体。
func fontSupports(f *opentype.Font, alphabet string) error {
	var buffer sfnt.Buffer
	for _, char := range alphabet {
		index, err := f.GlyphIndex(&buffer, char)
		if err != nil {
			return err
		}
		if index == 0 {
			return fmt.Errorf("missing character %q", char)
		}
	}
	return nil
}

// randomInt 为答案、目标位置及点击顺序生成密码学随机数。
func randomInt(n int) (int, error) {
	value, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0, fmt.Errorf("captcha: random: %w", err)
	}
	return int(value.Int64()), nil
}

// save 生成不可预测的挑战标识；对外响应不包含此处存储的答案。
func (c *Client) save(ctx context.Context, data storedChallenge) (string, error) {
	var nonce [32]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", fmt.Errorf("captcha: challenge ID: %w", err)
	}
	id := hex.EncodeToString(nonce[:])
	value, err := json.Marshal(data)
	if err != nil {
		return "", err
	}
	if err := c.store.Set(ctx, c.prefix+":"+data.Kind+":"+id, value, c.ttl); err != nil {
		return "", fmt.Errorf("captcha: save challenge: %w", err)
	}
	return id, nil
}

// take 只消费指定类型的挑战，存储故障与错误答案分别返回。
func (c *Client) take(ctx context.Context, kind, id string) (*storedChallenge, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(id) != 64 {
		return nil, nil
	}
	if _, err := hex.DecodeString(id); err != nil {
		return nil, nil
	}
	value, err := c.store.Take(ctx, c.prefix+":"+kind+":"+id)
	if err != nil {
		return nil, fmt.Errorf("captcha: consume challenge: %w", err)
	}
	if len(value) == 0 {
		return nil, nil
	}
	var stored storedChallenge
	if err := json.Unmarshal(value, &stored); err != nil {
		return nil, fmt.Errorf("captcha: invalid stored challenge: %w", err)
	}
	if stored.Kind != kind {
		return nil, errors.New("captcha: stored challenge kind mismatch")
	}
	return &stored, nil
}

// expiresIn 返回有效期的秒数，向上取整使不足一秒的挑战也有可展示时长。
func (c *Client) expiresIn() int64 {
	return int64(math.Ceil(c.ttl.Seconds()))
}

// uniqueRunes 去重并拒绝不可见字符，确保题库不会产生不可输入或无法区分的空白项。
func uniqueRunes(value string) ([]rune, error) {
	seen := make(map[rune]bool)
	var chars []rune
	for _, char := range value {
		if !unicode.IsGraphic(char) || unicode.IsSpace(char) {
			return nil, errors.New("captcha: alphabet contains whitespace or control characters")
		}
		if !seen[char] {
			chars = append(chars, char)
			seen[char] = true
		}
	}
	return chars, nil
}
