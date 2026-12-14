package captcha

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
)

//go:embed assets/CaptchaSansSC-Semibold.ttf
var chineseFont []byte

const defaultCharacters = "春夏秋冬山川湖海风云星月花草树木青竹松林飞鸟鱼鹿江河天地日夜清明安宁远近高低红蓝紫白金玉书画诗歌琴棋墨香雨雪彩虹光影"

// ClickConfig 配置文字顺序点选题；零值在四字主图中要求依次点选三个字。
type ClickConfig struct {
	Width             int           // 主图宽度，默认 480 像素。
	Height            int           // 主图高度，默认 320 像素。
	CharacterCount    int           // 主图显示字数，默认 4，范围 2～9。
	PointCount        int           // 按顺序点选的字数，默认 3，不超过主图字数。
	FontSize          int           // 主图字号，默认 60 像素。
	ThumbnailWidth    int           // 顺序提示图宽度，默认 PointCount*42+12 像素。
	ThumbnailHeight   int           // 顺序提示图高度，默认 48 像素。
	ThumbnailFontSize int           // 顺序提示图字号，默认 28 像素；与主图共用 FontData。
	Tolerance         float64       // 笔画外接区域容差，默认 3 像素，范围 0～10。
	Characters        string        // 题库，默认使用内嵌字体覆盖的汉字；扩展字库需同时提供字体。
	FontData          []byte        // 可选 TTF/OTF 字体，默认内嵌的 Noto Sans SC 子集。
	Backgrounds       []image.Image // 可选背景池；为空生成内置预设背景，否则随机选择并缩放。
}

// ClickOptions 覆盖本次生成的背景、题库和字体；零值字段继承客户端配置。
type ClickOptions struct {
	Background image.Image // 单次主图背景；nil 使用全局背景池或内置预设背景。调用期间勿修改像素。
	Characters string      // 单次题库，按单个 Unicode 字符抽样；空字符串使用全局或默认题库。
	FontData   []byte      // 单次 TTF/OTF；为空使用客户端字体，需覆盖本次题库全部字形。
}

// ClickChallenge 仅返回带文字的主图及顺序提示图片，不暴露目标坐标或文字答案。
type ClickChallenge struct {
	ID              string `json:"id"`              // 一次性挑战标识。
	Image           string `json:"image"`           // 主图，PNG Data URL。
	Thumbnail       string `json:"thumbnail"`       // 从左到右为点选顺序的提示图，PNG Data URL。
	Width           int    `json:"width"`           // 主图原始宽度，像素。
	Height          int    `json:"height"`          // 主图原始高度，像素。
	ThumbnailWidth  int    `json:"thumbnailWidth"`  // 顺序提示图原始宽度，像素。
	ThumbnailHeight int    `json:"thumbnailHeight"` // 顺序提示图原始高度，像素。
	PointCount      int    `json:"pointCount"`      // 需要按顺序提交的坐标数量。
	ExpiresIn       int64  `json:"expiresIn"`       // 有效时长，秒。
}

// defaults 在初始化时校验题库、数量与网格容量，确保文字可完整绘制且区域不重叠。
func (config *ClickConfig) defaults() error {
	if config.Width == 0 {
		config.Width = 480
	}
	if config.Height == 0 {
		config.Height = 320
	}
	if config.CharacterCount == 0 {
		config.CharacterCount = 4
	}
	if config.PointCount == 0 {
		config.PointCount = 3
	}
	if config.FontSize == 0 {
		config.FontSize = 60
	}
	if config.Tolerance == 0 {
		config.Tolerance = 3
	}
	if config.Characters == "" {
		config.Characters = defaultCharacters
	}
	chars, err := uniqueRunes(config.Characters)
	if err != nil {
		return err
	}
	config.Characters = string(chars)
	if config.CharacterCount < 2 || config.CharacterCount > 9 || config.PointCount < 1 || config.PointCount > config.CharacterCount || len(chars) < config.CharacterCount || config.Width > 2048 || config.Height > 2048 || config.FontSize < 20 || config.FontSize > 128 || !finite(config.Tolerance) || config.Tolerance < 0 || config.Tolerance > 10 {
		return errors.New("captcha: invalid click dimensions, counts, alphabet or tolerance")
	}
	if config.ThumbnailWidth == 0 {
		config.ThumbnailWidth = config.PointCount*42 + 12
	}
	if config.ThumbnailHeight == 0 {
		config.ThumbnailHeight = 48
	}
	if config.ThumbnailFontSize == 0 {
		config.ThumbnailFontSize = 28
	}
	if config.ThumbnailWidth <= 12 || config.ThumbnailWidth > 2048 || config.ThumbnailHeight <= 8 || config.ThumbnailHeight > 512 || config.ThumbnailFontSize < 8 || config.ThumbnailFontSize > 128 {
		return errors.New("captcha: invalid click thumbnail dimensions or font size")
	}
	thumbSide := min((config.ThumbnailWidth-12)/config.PointCount-2, config.ThumbnailHeight-8)
	if float64(config.ThumbnailFontSize) > float64(thumbSide)*.76 {
		return errors.New("captcha: click thumbnail too small for configured font size")
	}
	cols := int(math.Ceil(math.Sqrt(float64(config.CharacterCount))))
	rows := (config.CharacterCount + cols - 1) / cols
	side := config.FontSize * 3 / 2
	if config.Width/cols < side+24 || config.Height/rows < side+24 {
		return errors.New("captcha: click image too small for configured glyphs")
	}
	return validateBackgrounds(config.Backgrounds)
}

// GenerateClick 随机放置不重复文字并生成顺序提示；最多传一组素材，答案区域仅写入存储。
func (c *Client) GenerateClick(ctx context.Context, options ...ClickOptions) (*ClickChallenge, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	config := c.click
	if len(options) > 1 {
		return nil, errors.New("captcha: expected at most one ClickOptions")
	}
	clickFont := c.clickFont
	if len(options) == 1 {
		input := options[0]
		if input.Background != nil {
			config.Backgrounds = []image.Image{input.Background}
			if err := validateBackgrounds(config.Backgrounds); err != nil {
				return nil, err
			}
		}
		if input.Characters != "" {
			chars, err := uniqueRunes(input.Characters)
			if err != nil {
				return nil, err
			}
			if len(chars) < config.CharacterCount {
				return nil, errors.New("captcha: not enough distinct click characters")
			}
			config.Characters = string(chars)
		}
		if len(input.FontData) != 0 {
			var err error
			clickFont, err = parseFont(input.FontData, config.Characters)
			if err != nil {
				return nil, fmt.Errorf("captcha: click font: %w", err)
			}
		} else if input.Characters != "" {
			if err := fontSupports(clickFont, config.Characters); err != nil {
				return nil, fmt.Errorf("captcha: click font: %w", err)
			}
		}
	}
	chars := []rune(config.Characters)
	// 部分 Fisher-Yates 抽样，主图文字和验证目标均不重复。
	for i := 0; i < config.CharacterCount; i++ {
		j, err := randomInt(len(chars) - i)
		if err != nil {
			return nil, err
		}
		chars[i], chars[i+j] = chars[i+j], chars[i]
	}
	canvas, err := renderBackground(config.Width, config.Height, config.Backgrounds)
	if err != nil {
		return nil, err
	}
	cols := int(math.Ceil(math.Sqrt(float64(config.CharacterCount))))
	rows := (config.CharacterCount + cols - 1) / cols
	cellW, cellH := config.Width/cols, config.Height/rows
	side := config.FontSize * 3 / 2
	areas := make([]rectangle, config.CharacterCount)
	for i := 0; i < config.CharacterCount; i++ {
		x, err := randomInt(cellW - side - 23)
		if err != nil {
			return nil, err
		}
		y, err := randomInt(cellH - side - 23)
		if err != nil {
			return nil, err
		}
		x, y = x+12+(i%cols)*cellW, y+12+(i/cols)*cellH
		angle, err := randomInt(31)
		if err != nil {
			return nil, err
		}
		letter, err := glyph(clickFont, chars[i], float64(config.FontSize), side, color.RGBA{255, 246, 211, 255})
		if err != nil {
			return nil, err
		}
		letter = rotate(letter, float64(angle-15)*math.Pi/180)
		bounds := inkBounds(letter).Add(image.Pt(x, y))
		areas[i] = rectangle{MinX: float64(bounds.Min.X), MinY: float64(bounds.Min.Y), MaxX: float64(bounds.Max.X), MaxY: float64(bounds.Max.Y)}
		// 深色描边让浅色文字在外部亮背景上也可辨认，目标区域仍以真实笔画为准。
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				if dx != 0 || dy != 0 {
					draw.DrawMask(canvas, image.Rect(x+dx, y+dy, x+side+dx, y+side+dy), image.NewUniform(color.RGBA{24, 35, 48, 255}), image.Point{}, letter, image.Point{}, draw.Over)
				}
			}
		}
		draw.Draw(canvas, image.Rect(x, y, x+side, y+side), letter, image.Point{}, draw.Over)
	}
	order := make([]int, config.CharacterCount)
	for i := range order {
		order[i] = i
	}
	for i := 0; i < config.PointCount; i++ {
		j, err := randomInt(len(order) - i)
		if err != nil {
			return nil, err
		}
		order[i], order[i+j] = order[i+j], order[i]
	}
	thumb := image.NewRGBA(image.Rect(0, 0, config.ThumbnailWidth, config.ThumbnailHeight))
	draw.Draw(thumb, thumb.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	thumbCell := (config.ThumbnailWidth - 12) / config.PointCount
	thumbSide := min(thumbCell-2, config.ThumbnailHeight-8)
	targets := make([]rectangle, config.PointCount)
	for i := 0; i < config.PointCount; i++ {
		index := order[i]
		targets[i] = areas[index]
		letter, err := glyph(clickFont, chars[index], float64(config.ThumbnailFontSize), thumbSide, color.RGBA{28, 43, 62, 255})
		if err != nil {
			return nil, err
		}
		x, y := i*thumbCell+6+(thumbCell-2-thumbSide)/2, (config.ThumbnailHeight-thumbSide)/2
		draw.Draw(thumb, image.Rect(x, y, x+thumbSide, y+thumbSide), letter, image.Point{}, draw.Over)
	}
	encoded, err := encodePNG(canvas)
	if err != nil {
		return nil, err
	}
	prompt, err := encodePNG(thumb)
	if err != nil {
		return nil, err
	}
	id, err := c.save(ctx, storedChallenge{Kind: "click", Targets: targets, Tolerance: config.Tolerance, Width: config.Width, Height: config.Height})
	if err != nil {
		return nil, err
	}
	return &ClickChallenge{ID: id, Image: encoded, Thumbnail: prompt, Width: config.Width, Height: config.Height, ThumbnailWidth: config.ThumbnailWidth, ThumbnailHeight: config.ThumbnailHeight, PointCount: config.PointCount, ExpiresIn: c.expiresIn()}, nil
}

// VerifyClick 原子消费挑战，逐项核对坐标数量、顺序及目标区域。
func (c *Client) VerifyClick(ctx context.Context, id string, points []Point) (bool, error) {
	stored, err := c.take(ctx, "click", id)
	if err != nil || stored == nil {
		return false, err
	}
	if len(points) != len(stored.Targets) || len(points) == 0 {
		return false, nil
	}
	for i, point := range points {
		area := stored.Targets[i]
		if !finite(point.X) || !finite(point.Y) || point.X < 0 || point.Y < 0 || point.X >= float64(stored.Width) || point.Y >= float64(stored.Height) || point.X < area.MinX-stored.Tolerance || point.X > area.MaxX+stored.Tolerance || point.Y < area.MinY-stored.Tolerance || point.Y > area.MaxY+stored.Tolerance {
			return false, nil
		}
	}
	return true, nil
}
