// Command custom 演示由应用加载外部图片、文字及字体后传入验证码库。
package main

import (
	"context"
	"encoding/base64"
	"flag"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"

	captcha "github.com/kuangshp/k-captcha"
)

// main 解析外部资源参数；未传的素材由客户端使用默认值。
func main() {
	background := flag.String("background", "", "PNG/JPEG/GIF background path; empty uses default")
	characters := flag.String("characters", "", "click character pool; empty uses default")
	font := flag.String("font", "", "TTF/OTF covering custom characters; empty uses bundled font")
	out := flag.String("out", "./captcha-images", "PNG output directory")
	flag.Parse()
	if err := run(*background, *characters, *font, *out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run 将文件读取留在调用方，库仅接收图像和字体数据，不主动访问磁盘或远程地址。
func run(path, characters, fontPath, out string) error {
	var bg image.Image
	if path != "" {
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()
		bg, _, err = image.Decode(file)
		if err != nil {
			return err
		}
	}
	var fontData []byte
	if fontPath != "" {
		var err error
		fontData, err = os.ReadFile(fontPath)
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
