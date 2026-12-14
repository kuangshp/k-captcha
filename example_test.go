package captcha_test

import (
	"context"
	"embed"
	"fmt"

	captcha "github.com/kuangshp/k-captcha"
)

//go:embed assets/original/*.png
var exampleBackgrounds embed.FS

// ExampleLoadImagesFS 使用编译时嵌入的图片池，调用方不再手动打开文件或解码图片。
func ExampleLoadImagesFS() {
	backgrounds, err := captcha.LoadImagesFS(exampleBackgrounds, "assets/original/*.png")
	if err != nil {
		fmt.Println(err)
		return
	}
	client, err := captcha.New(captcha.Config{
		Slide: captcha.SlideConfig{Backgrounds: backgrounds},
		Click: captcha.ClickConfig{Backgrounds: backgrounds},
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(len(backgrounds), client != nil)
	// Output: 7 true
}

// ExampleLoadImageFS 从同一embed.FS按资源名加载单张图片。
func ExampleLoadImageFS() {
	img, err := captcha.LoadImageFS(exampleBackgrounds, "assets/original/1.png")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(img.Bounds().Dx(), img.Bounds().Dy())
	// Output: 310 155
}

// ExampleConfig_layout 演示在后端一次配置三类验证码尺寸和实际文字字号；省略字段采用默认值。
func ExampleConfig_layout() {
	client, err := captcha.New(captcha.Config{
		Text:  captcha.TextConfig{Width: 200, Height: 64, FontSize: 32},
		Slide: captcha.SlideConfig{Width: 420, Height: 210, PieceSize: 56},
		Click: captcha.ClickConfig{
			Width: 360, Height: 240, FontSize: 40,
			ThumbnailWidth: 180, ThumbnailHeight: 64, ThumbnailFontSize: 32,
		},
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	ctx := context.Background()
	text, err := client.GenerateText(ctx)
	if err != nil {
		fmt.Println(err)
		return
	}
	slide, err := client.GenerateSlide(ctx)
	if err != nil {
		fmt.Println(err)
		return
	}
	click, err := client.GenerateClick(ctx)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("text: %dx%d\n", text.Width, text.Height)
	fmt.Printf("slide: %dx%d, piece: %dx%d\n", slide.Width, slide.Height, slide.PieceWidth, slide.PieceHeight)
	fmt.Printf("click: %dx%d, thumbnail: %dx%d\n", click.Width, click.Height, click.ThumbnailWidth, click.ThumbnailHeight)
	// Output:
	// text: 200x64
	// slide: 420x210, piece: 56x56
	// click: 360x240, thumbnail: 180x64
}
