// Command basic 生成真实题图，并可在终端交互验证三类验证码。
package main

import (
	"context"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	captcha "github.com/kuangshp/k-captcha"
)

// main 解析示例参数；题图写入用户指定目录，不记录服务端答案。
func main() {
	kind := flag.String("kind", "all", "all, text, slide, click")
	out := flag.String("out", "./captcha-images", "PNG output directory")
	verify := flag.Bool("verify", false, "interactively verify one challenge")
	flag.Parse()
	if err := run(context.Background(), *kind, *out, *verify); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run 复用同一内存客户端完成生成和验证；不要在两次操作之间重建默认客户端。
func run(ctx context.Context, kind, out string, verify bool) error {
	if kind != "all" && kind != "text" && kind != "slide" && kind != "click" {
		return errors.New("kind must be all, text, slide or click")
	}
	if kind == "all" && verify {
		return errors.New("use -kind text, slide or click with -verify")
	}
	if err := os.MkdirAll(out, 0755); err != nil {
		return err
	}
	client, err := captcha.New(captcha.Config{})
	if err != nil {
		return err
	}
	if kind == "all" || kind == "text" {
		challenge, err := client.GenerateText(ctx)
		if err != nil {
			return err
		}
		if err := writePNG(filepath.Join(out, "text.png"), challenge.Image); err != nil {
			return err
		}
		fmt.Println("text:", filepath.Join(out, "text.png"))
		if verify {
			fmt.Print("输入图片中的字母数字：")
			var answer string
			if _, err := fmt.Scanln(&answer); err != nil {
				return err
			}
			ok, err := client.VerifyText(ctx, challenge.ID, answer)
			if err != nil {
				return err
			}
			fmt.Println("验证结果：", ok)
		}
	}
	if kind == "all" || kind == "slide" {
		challenge, err := client.GenerateSlide(ctx)
		if err != nil {
			return err
		}
		if err := writePNG(filepath.Join(out, "slide-background.png"), challenge.Background); err != nil {
			return err
		}
		if err := writePNG(filepath.Join(out, "slide-piece.png"), challenge.Piece); err != nil {
			return err
		}
		fmt.Printf("slide: %s，拼图轨道 Y=%d，原图 %d×%d\n", filepath.Join(out, "slide-background.png"), challenge.Y, challenge.Width, challenge.Height)
		if verify {
			fmt.Print("输入拼图左上角对齐缺口时的原图 X 坐标：")
			point := captcha.Point{Y: float64(challenge.Y)}
			if _, err := fmt.Scanln(&point.X); err != nil {
				return err
			}
			ok, err := client.VerifySlide(ctx, challenge.ID, point)
			if err != nil {
				return err
			}
			fmt.Println("验证结果：", ok)
		}
	}
	if kind == "all" || kind == "click" {
		challenge, err := client.GenerateClick(ctx)
		if err != nil {
			return err
		}
		if err := writePNG(filepath.Join(out, "click.png"), challenge.Image); err != nil {
			return err
		}
		if err := writePNG(filepath.Join(out, "click-thumbnail.png"), challenge.Thumbnail); err != nil {
			return err
		}
		fmt.Println("click:", filepath.Join(out, "click.png"), "；顺序提示：", filepath.Join(out, "click-thumbnail.png"))
		if verify {
			points := make([]captcha.Point, challenge.PointCount)
			for i := range points {
				fmt.Printf("输入第 %d 个字中心的原图 X Y 坐标（空格分隔）：", i+1)
				if _, err := fmt.Scanln(&points[i].X, &points[i].Y); err != nil {
					return err
				}
			}
			ok, err := client.VerifyClick(ctx, challenge.ID, points)
			if err != nil {
				return err
			}
			fmt.Println("验证结果：", ok)
		}
	}
	return nil
}

// writePNG 将公开题图的 Data URL 解码为本地 PNG，方便查看。
func writePNG(path, dataURL string) error {
	data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(dataURL, "data:image/png;base64,"))
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}
