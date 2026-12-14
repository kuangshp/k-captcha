// Command custom 演示由应用嵌入自己的图片、文字及字体后传入验证码库。
package main

import (
	"context"
	"embed"
	"encoding/base64"
	"flag"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"

	captcha "github.com/kuangshp/k-captcha"
)

//go:embed assets/*
var materials embed.FS

// main 选择编译时嵌入的素材；资源名为空时使用客户端默认值。
func main() {
	background := flag.String("background", "assets/background.png", "embedded PNG/JPEG/GIF resource name; empty uses default")
	characters := flag.String("characters", "", "click character pool; empty uses default")
	font := flag.String("font", "", "embedded TTF/OTF resource name; empty uses bundled font")
	out := flag.String("out", "./captcha-images", "PNG output directory")
	flag.Parse()
	if err := run(*background, *characters, *font, *out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run 从二进制内嵌素材加载图片与字体，再传入验证码生成接口。
func run(backgroundName, characters, fontName, out string) error {
	var bg image.Image
	if backgroundName != "" {
		var err error
		bg, err = captcha.LoadImageFS(materials, backgroundName)
		if err != nil {
			return err
		}
	}
	var fontData []byte
	if fontName != "" {
		var err error
		fontData, err = materials.ReadFile(fontName)
		if err != nil {
			return err
		}
	}
	client, err := captcha.New(captcha.Config{})
	if err != nil {
		return err
	}
	ctx := context.Background()
	slide, err := client.GenerateSlide(ctx, captcha.SlideOptions{Background: bg})
	if err != nil {
		return err
	}
	click, err := client.GenerateClick(ctx, captcha.ClickOptions{Background: bg, Characters: characters, FontData: fontData})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0755); err != nil {
		return err
	}
	for name, dataURL := range map[string]string{"slide-background.png": slide.Background, "slide-piece.png": slide.Piece, "click.png": click.Image, "click-thumbnail.png": click.Thumbnail} {
		data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(dataURL, "data:image/png;base64,"))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(out, name), data, 0644); err != nil {
			return err
		}
	}
	fmt.Println("Generated custom slide/click images in", out)
	return nil
}
