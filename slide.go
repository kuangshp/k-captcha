package captcha

import (
	"context"
	"errors"
	"image"
	"image/color"
	"math"
)

// SlideConfig 配置横向拖动的拼图验证码，零值为 310×155、48 像素拼图。
type SlideConfig struct {
	Width       int           // 背景宽度，默认 310 像素。
	Height      int           // 背景高度，默认 155 像素。
	PieceSize   int           // 拼图外接正方形边长，默认 48 像素。
	Tolerance   float64       // 校验位置容差，默认 5 像素。
	Backgrounds []image.Image // 可选背景；为空使用内置预设背景，非空时随机选取并缩放。
}

// SlideOptions 只覆盖本次生成的素材，不修改客户端的全局配置。
type SlideOptions struct {
	Background image.Image // 单次背景；nil 使用 SlideConfig.Backgrounds 或内置预设背景。调用期间勿修改像素。
}

// SlideChallenge 提供缺口背景、透明拼图与布局参数，不返回正确横坐标。
type SlideChallenge struct {
	ID          string `json:"id"`          // 一次性挑战标识。
	Background  string `json:"background"`  // 含缺口背景，PNG Data URL；不提供完整原图。
	Piece       string `json:"piece"`       // 透明底拼图，PNG Data URL。
	Width       int    `json:"width"`       // 背景原始宽度，像素。
	Height      int    `json:"height"`      // 背景原始高度，像素。
	PieceWidth  int    `json:"pieceWidth"`  // 拼图外接矩形宽度，像素。
	PieceHeight int    `json:"pieceHeight"` // 拼图外接矩形高度，像素。
	Y           int    `json:"y"`           // 固定拖动轨道纵坐标，原图像素。
	ExpiresIn   int64  `json:"expiresIn"`   // 有效时长，秒。
}

// defaults 校验拼图放置范围和容差，避免配置生成无法完成的挑战。
func (config *SlideConfig) defaults() error {
	if config.Width == 0 {
		config.Width = 310
	}
	if config.Height == 0 {
		config.Height = 155
	}
	if config.PieceSize == 0 {
		config.PieceSize = 48
	}
	if config.Tolerance == 0 {
		config.Tolerance = 5
	}
	if config.PieceSize < 32 || config.PieceSize > 256 || config.Width < config.PieceSize*3 || config.Height < config.PieceSize+16 || config.Width > 2048 || config.Height > 2048 || !finite(config.Tolerance) || config.Tolerance < 0 || config.Tolerance > float64(config.PieceSize)/4 {
		return errors.New("captcha: invalid slide dimensions, piece size or tolerance")
	}
	return validateBackgrounds(config.Backgrounds)
}

// GenerateSlide 独立随机选择缺口位置，裁切拼图并保存校验坐标；最多传一组单次素材。
func (c *Client) GenerateSlide(ctx context.Context, options ...SlideOptions) (*SlideChallenge, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	config := c.slide
	if len(options) > 1 {
		return nil, errors.New("captcha: expected at most one SlideOptions")
	}
	if len(options) == 1 && options[0].Background != nil {
		config.Backgrounds = []image.Image{options[0].Background}
		if err := validateBackgrounds(config.Backgrounds); err != nil {
			return nil, err
		}
	}
	canvas, err := renderBackground(config.Width, config.Height, config.Backgrounds)
	if err != nil {
		return nil, err
	}
	x, err := randomInt(config.Width - config.PieceSize*2 - 8)
	if err != nil {
		return nil, err
	}
	x += config.PieceSize + 4
	y, err := randomInt(config.Height - config.PieceSize - 15)
	if err != nil {
		return nil, err
	}
	y += 8
	piece := image.NewRGBA(image.Rect(0, 0, config.PieceSize, config.PieceSize))
	for py := 0; py < config.PieceSize; py++ {
		for px := 0; px < config.PieceSize; px++ {
			if !puzzleMask(px, py, config.PieceSize) {
				continue
			}
			original := canvas.RGBAAt(x+px, y+py)
			piece.SetRGBA(px, py, original)
			cut := color.RGBA{original.R / 3, original.G / 3, original.B / 3, 255}
			if !puzzleMask(px-1, py, config.PieceSize) || !puzzleMask(px+1, py, config.PieceSize) || !puzzleMask(px, py-1, config.PieceSize) || !puzzleMask(px, py+1, config.PieceSize) {
				cut = color.RGBA{230, 235, 240, 255}
			}
			canvas.SetRGBA(x+px, y+py, cut)
		}
	}
	bg, err := encodePNG(canvas)
	if err != nil {
		return nil, err
	}
	block, err := encodePNG(piece)
	if err != nil {
		return nil, err
	}
	id, err := c.save(ctx, storedChallenge{Kind: "slide", Position: Point{X: float64(x), Y: float64(y)}, Tolerance: config.Tolerance})
	if err != nil {
		return nil, err
	}
	return &SlideChallenge{ID: id, Background: bg, Piece: block, Width: config.Width, Height: config.Height, PieceWidth: config.PieceSize, PieceHeight: config.PieceSize, Y: y, ExpiresIn: c.expiresIn()}, nil
}

// VerifySlide 原子消费挑战并按原图坐标校验；坐标为拼图外接矩形左上角。
func (c *Client) VerifySlide(ctx context.Context, id string, position Point) (bool, error) {
	stored, err := c.take(ctx, "slide", id)
	if err != nil || stored == nil {
		return false, err
	}
	return finite(position.X) && finite(position.Y) && math.Abs(position.X-stored.Position.X) <= stored.Tolerance && math.Abs(position.Y-stored.Position.Y) <= stored.Tolerance, nil
}

// puzzleMask 以矩形与圆的并差集生成原创拼图轮廓，不依赖第三方模板图。
func puzzleMask(x, y, size int) bool {
	if x < 0 || y < 0 || x >= size || y >= size {
		return false
	}
	r, mid := size/6, size/2
	circle := func(cx, cy int) bool { return (x-cx)*(x-cx)+(y-cy)*(y-cy) <= r*r }
	inside := (x >= r && x <= size-r-1 && y >= r && y <= size-r-1) || circle(mid, r) || circle(size-r-1, mid)
	return inside && !circle(r, mid) && !circle(mid, size-r-1)
}

// finite 拒绝 NaN 和无穷值，避免非有限坐标绕过距离比较。
func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}
