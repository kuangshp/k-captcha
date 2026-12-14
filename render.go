package captcha

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"math/rand/v2"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// validateBackgrounds 在素材进入客户端或单次生成入口时检查可绘制区域。
func validateBackgrounds(images []image.Image) error {
	for _, img := range images {
		if img == nil || img.Bounds().Empty() {
			return errors.New("captcha: background is empty")
		}
	}
	return nil
}

// renderBackground 供滑块与点选共用背景选择、缩放逻辑；没有外部图片时生成默认山景。
func renderBackground(width, height int, images []image.Image) (*image.RGBA, error) {
	if len(images) == 0 {
		return background(width, height), nil
	}
	index, err := randomInt(len(images))
	if err != nil {
		return nil, err
	}
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	src := images[index]
	xdraw.BiLinear.Scale(canvas, canvas.Bounds(), src, src.Bounds(), xdraw.Src, nil)
	return canvas, nil
}

// encodePNG 返回可直接赋给网页或 uni-app 图片 src 的 PNG Data URL。
func encodePNG(img image.Image) (string, error) {
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buffer.Bytes()), nil
}

// background 绘制原创的渐变山景与纹理，不依赖外部图片服务或第三方照片。
func background(width, height int) *image.RGBA {
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	phase := rand.Float64() * 2 * math.Pi // 装饰背景变化不参与答案或挑战标识生成。
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			wave := 10*math.Sin(float64(x)/21+phase) + 7*math.Cos(float64(x+y)/13)
			// 小块纹理避免逐像素白噪声使 PNG 难以压缩，减轻验证码接口带宽。
			noise := (x/4+y/4)%7 - 3
			depth := float64(y) / float64(height)
			if depth > .46+.19*math.Sin(float64(x)/float64(width)*11)+.06*math.Cos(float64(x)/17) {
				canvas.SetRGBA(x, y, color.RGBA{uint8(52 + noise), uint8(90 + wave + float64(noise)), uint8(105 + noise), 255})
			} else {
				canvas.SetRGBA(x, y, color.RGBA{uint8(104 + wave + float64(noise)), uint8(155 + noise), uint8(180 + noise), 255})
			}
		}
	}
	return canvas
}

// glyph 以留白方块绘制单字，旋转时保留完整笔画并返回透明底图。
func glyph(f *opentype.Font, char rune, size float64, side int, ink color.Color) (*image.RGBA, error) {
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return nil, err
	}
	defer face.Close()
	canvas := image.NewRGBA(image.Rect(0, 0, side, side))
	drawer := font.Drawer{Dst: canvas, Src: image.NewUniform(ink), Face: face}
	bounds, _ := drawer.BoundString(string(char))
	drawer.Dot = fixed.Point26_6{
		X: fixed.I(side/2) - (bounds.Min.X+bounds.Max.X)/2,
		Y: fixed.I(side/2) - (bounds.Min.Y+bounds.Max.Y)/2,
	}
	drawer.DrawString(string(char))
	return canvas, nil
}

// rotate 对单字进行小角度旋转；留白区域防止边缘笔画被截断。
func rotate(src *image.RGBA, angle float64) *image.RGBA {
	dst := image.NewRGBA(src.Bounds())
	center := float64(src.Bounds().Dx()-1) / 2
	cos, sin := math.Cos(angle), math.Sin(angle)
	for y := 0; y < dst.Bounds().Dy(); y++ {
		for x := 0; x < dst.Bounds().Dx(); x++ {
			sx := int(math.Round(cos*(float64(x)-center) + sin*(float64(y)-center) + center))
			sy := int(math.Round(-sin*(float64(x)-center) + cos*(float64(y)-center) + center))
			if image.Pt(sx, sy).In(src.Bounds()) {
				dst.SetRGBA(x, y, src.RGBAAt(sx, sy))
			}
		}
	}
	return dst
}

// inkBounds 取得真实笔画范围，避免将大块透明留白算作点选命中区域。
func inkBounds(img *image.RGBA) image.Rectangle {
	bounds := image.Rectangle{}
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			if img.RGBAAt(x, y).A != 0 {
				bounds = bounds.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return bounds
}

// copyBackgrounds 归一化并复制背景的像素，调用方初始化后可安全复用自己的图像。
func copyBackgrounds(images []image.Image) []image.Image {
	result := make([]image.Image, len(images))
	for i, src := range images {
		img := image.NewRGBA(image.Rect(0, 0, src.Bounds().Dx(), src.Bounds().Dy()))
		draw.Draw(img, img.Bounds(), src, src.Bounds().Min, draw.Src)
		result[i] = img
	}
	return result
}
