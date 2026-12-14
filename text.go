package captcha

import (
	"context"
	"crypto/subtle"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"math/rand/v2"
	"strings"
)

// TextConfig 控制字母数字验证码；零值生成 140×46、四位不区分大小写的验证码。
type TextConfig struct {
	Width         int    // 图片宽度，默认 140 像素。
	Height        int    // 图片高度，默认 46 像素。
	FontSize      int    // 字号，原图像素；0 按字符格自动适配，显式设置需为旋转留白。
	Length        int    // 答案长度，默认 4，范围 1～12。
	Alphabet      string // 默认去除易混淆字符的字母数字；纯数字可设为 0123456789。
	CaseSensitive bool   // 是否区分大小写，默认 false；验证会去除答案首尾空白。
	FontData      []byte // 可选 TTF/OTF 数据，默认内嵌 Go Regular 字体。
}

// TextChallenge 是可以发送给前端的文字题图，不包含答案。
type TextChallenge struct {
	ID        string `json:"id"`        // 一次性挑战标识。
	Image     string `json:"image"`     // PNG Data URL。
	Width     int    `json:"width"`     // 原图宽度，像素。
	Height    int    `json:"height"`    // 原图高度，像素。
	ExpiresIn int64  `json:"expiresIn"` // 有效时长，秒。
}

// defaults 应用零值默认参数并在构造边界一次校验绘图尺寸。
func (config *TextConfig) defaults() error {
	if config.Width == 0 {
		config.Width = 140
	}
	if config.Height == 0 {
		config.Height = 46
	}
	if config.Length == 0 {
		config.Length = 4
	}
	if config.Alphabet == "" {
		config.Alphabet = "234567890abcdefghjkmnpqrstuvwxyz"
	}
	chars, err := uniqueRunes(config.Alphabet)
	if err != nil {
		return err
	}
	config.Alphabet = string(chars)
	if len(chars) < 2 || config.Length < 1 || config.Length > 12 || config.Width < config.Length*18 || config.Width > 2048 || config.Height < 32 || config.Height > 512 {
		return errors.New("captcha: invalid text dimensions, length or alphabet")
	}
	side := min(config.Height, config.Width/config.Length)
	if config.FontSize < 0 || (config.FontSize != 0 && (config.FontSize < 8 || float64(config.FontSize) > float64(side)*.76)) {
		return errors.New("captcha: text font size must fit the image with rotation margins")
	}
	return nil
}

// GenerateText 生成字母数字题图并保存答案；只有保存成功才返回挑战。
func (c *Client) GenerateText(ctx context.Context) (*TextChallenge, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	config := c.text
	chars := []rune(config.Alphabet)
	answer := make([]rune, config.Length)
	canvas := image.NewRGBA(image.Rect(0, 0, config.Width, config.Height))
	draw.Draw(canvas, canvas.Bounds(), image.NewUniform(color.RGBA{240, 244, 250, 255}), image.Point{}, draw.Src)
	cell := config.Width / config.Length
	side := min(config.Height, cell)
	fontSize := float64(config.FontSize)
	if fontSize == 0 {
		fontSize = float64(side) * .76
	}
	for i := range answer {
		index, err := randomInt(len(chars))
		if err != nil {
			return nil, err
		}
		answer[i] = chars[index]
		ink := color.RGBA{uint8(25 + rand.IntN(70)), uint8(30 + rand.IntN(70)), uint8(50 + rand.IntN(70)), 255}
		letter, err := glyph(c.textFont, answer[i], fontSize, side, ink)
		if err != nil {
			return nil, err
		}
		letter = rotate(letter, (rand.Float64()-.5)*.4)
		x, y := i*cell+(cell-side)/2, (config.Height-side)/2
		draw.Draw(canvas, image.Rect(x, y, x+side, y+side), letter, image.Point{}, draw.Over)
	}
	for i := 0; i < config.Width*config.Height/35; i++ {
		canvas.SetRGBA(rand.IntN(config.Width), rand.IntN(config.Height), color.RGBA{150, 170, 190, 255})
	}
	// 两条细波纹干扰线保持字符可读，不遮盖大面积笔画。
	for line := 0; line < 2; line++ {
		base := config.Height * (line + 1) / 3
		for x := 0; x < config.Width; x++ {
			y := base + int(3*float64((x/8+line)%3-1))
			canvas.SetRGBA(x, y, color.RGBA{125, 150, 175, 255})
		}
	}
	encoded, err := encodePNG(canvas)
	if err != nil {
		return nil, err
	}
	id, err := c.save(ctx, storedChallenge{Kind: "text", Answer: string(answer), CaseSensitive: config.CaseSensitive})
	if err != nil {
		return nil, err
	}
	return &TextChallenge{ID: id, Image: encoded, Width: config.Width, Height: config.Height, ExpiresIn: c.expiresIn()}, nil
}

// VerifyText 原子消费挑战并比较答案；错误、缺失、过期返回 false, nil。
func (c *Client) VerifyText(ctx context.Context, id, answer string) (bool, error) {
	stored, err := c.take(ctx, "text", id)
	if err != nil || stored == nil {
		return false, err
	}
	answer = strings.TrimSpace(answer)
	expected := stored.Answer
	if !stored.CaseSensitive {
		answer, expected = strings.ToLower(answer), strings.ToLower(expected)
	}
	return subtle.ConstantTimeCompare([]byte(answer), []byte(expected)) == 1, nil
}
