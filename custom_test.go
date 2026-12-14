package captcha

import (
	"image"
	"image/color"
	"image/draw"
	"sync"
	"testing"

	"golang.org/x/image/font/gofont/goregular"
)

// solidImage 为背景来源与像素副本测试创建可区分的外部图片。
func solidImage(ink color.Color) *image.RGBA {
	img := image.NewRGBA(image.Rect(11, 17, 211, 117))
	draw.Draw(img, img.Bounds(), image.NewUniform(ink), image.Point{}, draw.Src)
	return img
}

// TestPerCallSlideBackground 验证单次图片覆盖全局素材，未传或空选项仍使用全局配置。
func TestPerCallSlideBackground(t *testing.T) {
	blue, red := color.RGBA{20, 70, 180, 255}, color.RGBA{170, 35, 40, 255}
	global := solidImage(blue)
	client, store := newTestClient(t, Config{Slide: SlideConfig{Backgrounds: []image.Image{global}}})
	global.SetRGBA(11, 17, red)
	for _, custom := range []bool{true, false} {
		var options []SlideOptions
		if custom {
			options = []SlideOptions{{Background: solidImage(red)}}
		}
		challenge, err := client.GenerateSlide(t.Context(), options...)
		if err != nil {
			t.Fatal(err)
		}
		bg := decodeImage(t, challenge.Background, 310, 155)
		expected := blue
		if custom {
			expected = red
		}
		if color.RGBAModel.Convert(bg.At(0, 0)) != expected {
			t.Fatal("incorrect background source")
		}
		point := store.challenge(t, client, "slide", challenge.ID).Position
		if ok, err := client.VerifySlide(t.Context(), challenge.ID, point); !ok || err != nil {
			t.Fatalf("custom slide verification: %v %v", ok, err)
		}
	}
	if _, err := client.GenerateSlide(t.Context(), SlideOptions{}); err != nil {
		t.Fatal(err)
	}
}

// TestClickGlobalAndPerCallMaterials 验证点选全局背景、单次图片与题库/字体覆盖互不污染。
func TestClickGlobalAndPerCallMaterials(t *testing.T) {
	blue, red := color.RGBA{20, 70, 180, 255}, color.RGBA{170, 35, 40, 255}
	global := solidImage(blue)
	client, store := newTestClient(t, Config{Click: ClickConfig{Characters: "春夏秋冬", Backgrounds: []image.Image{global}}})
	global.SetRGBA(11, 17, red)
	challenge, err := client.GenerateClick(t.Context(), ClickOptions{Background: solidImage(red), Characters: "ABCD", FontData: goregular.TTF})
	if err != nil {
		t.Fatal(err)
	}
	main := decodeImage(t, challenge.Image, 480, 320)
	if color.RGBAModel.Convert(main.At(0, 0)) != red {
		t.Fatal("single-use background ignored")
	}
	thumb := decodeImage(t, challenge.Thumbnail, 138, 48)
	// 按独立的候选字形逐像素确认提示图只来自外部传入题库。
	font, err := parseFont(goregular.TTF, "ABCD")
	if err != nil {
		t.Fatal(err)
	}
	seen := make(map[rune]bool)
	for slot := 0; slot < challenge.PointCount; slot++ {
		var matched rune
		for _, char := range "ABCD" {
			letter, err := glyph(font, char, 28, 40, color.RGBA{28, 43, 62, 255})
			if err != nil {
				t.Fatal(err)
			}
			want := image.NewRGBA(image.Rect(0, 0, 40, 40))
			draw.Draw(want, want.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
			draw.Draw(want, want.Bounds(), letter, image.Point{}, draw.Over)
			equal := true
			for y := 0; y < 40 && equal; y++ {
				for x := 0; x < 40; x++ {
					if color.RGBAModel.Convert(thumb.At(slot*42+6+x, 4+y)) != want.RGBAAt(x, y) {
						equal = false
						break
					}
				}
			}
			if equal {
				matched = char
				break
			}
		}
		if matched == 0 || seen[matched] {
			t.Fatal("prompt ignored custom characters or repeated a target")
		}
		seen[matched] = true
	}
	correct := targetPoints(store.challenge(t, client, "click", challenge.ID))
	if ok, err := client.VerifyClick(t.Context(), challenge.ID, correct); !ok || err != nil {
		t.Fatalf("custom click verification: %v %v", ok, err)
	}
	// 下一次不传选项必须恢复已复制的全局背景和默认中文字体。
	inherited, err := client.GenerateClick(t.Context(), ClickOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if color.RGBAModel.Convert(decodeImage(t, inherited.Image, 480, 320).At(0, 0)) != blue {
		t.Fatal("global image was mutated")
	}
	if client.click.Characters != "春夏秋冬" {
		t.Fatal("single-use characters changed global config")
	}
	if err := fontSupports(client.clickFont, "春夏秋冬"); err != nil {
		t.Fatal("single-use font changed client font")
	}
	if _, err := client.GenerateClick(t.Context(), ClickOptions{Characters: "春夏秋冬"}); err != nil {
		t.Fatal(err)
	}
}

// TestCustomMaterialErrors 拒绝无效图片、不可见/不足题库及字体缺字，不悄悄替换成默认素材。
func TestCustomMaterialErrors(t *testing.T) {
	client, _ := newTestClient(t, Config{})
	if _, err := New(Config{Click: ClickConfig{Backgrounds: []image.Image{nil}}}); err == nil {
		t.Fatal("empty configured background accepted")
	}
	if _, err := client.GenerateSlide(t.Context(), SlideOptions{}, SlideOptions{}); err == nil {
		t.Fatal("multiple slide options accepted")
	}
	if _, err := client.GenerateSlide(t.Context(), SlideOptions{Background: image.NewRGBA(image.Rectangle{})}); err == nil {
		t.Fatal("empty slide background accepted")
	}
	if _, err := client.GenerateClick(t.Context(), ClickOptions{}, ClickOptions{}); err == nil {
		t.Fatal("multiple click options accepted")
	}
	for _, options := range []ClickOptions{
		{Background: image.NewRGBA(image.Rectangle{})}, {Characters: "春春夏夏"},
		{Characters: "春夏 秋冬"}, {Characters: "ABCD"},
		{Characters: "春夏秋冬", FontData: []byte("not a font")},
		{FontData: goregular.TTF},
	} {
		if _, err := client.GenerateClick(t.Context(), options); err == nil {
			t.Fatal("invalid click material accepted")
		}
	}
	// 全部未传时继续走库内默认背景、题库及字体。
	if _, err := client.GenerateSlide(t.Context(), SlideOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.GenerateClick(t.Context(), ClickOptions{}); err != nil {
		t.Fatal(err)
	}
}

// TestClickOnBrightBackground 外部白底仍应有足够的深色笔画轮廓，不让浅色文字消失。
func TestClickOnBrightBackground(t *testing.T) {
	client, _ := newTestClient(t, Config{})
	challenge, err := client.GenerateClick(t.Context(), ClickOptions{Background: solidImage(color.White)})
	if err != nil {
		t.Fatal(err)
	}
	img := decodeImage(t, challenge.Image, 480, 320)
	dark := 0
	for y := 0; y < 320; y++ {
		for x := 0; x < 480; x++ {
			pixel := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
			if pixel.R < 80 && pixel.G < 80 && pixel.B < 80 {
				dark++
			}
		}
	}
	if dark < 100 {
		t.Fatal("click text has no readable contrast against a bright background")
	}
}

// TestConcurrentCustomMaterials 验证不同请求的素材和字体在同一客户端并发生成时相互隔离。
func TestConcurrentCustomMaterials(t *testing.T) {
	client, _ := newTestClient(t, Config{})
	var group sync.WaitGroup
	for range 4 {
		group.Add(1)
		go func() {
			defer group.Done()
			if _, err := client.GenerateClick(t.Context(), ClickOptions{Characters: "ABCD", FontData: goregular.TTF}); err != nil {
				t.Error(err)
			}
			if _, err := client.GenerateClick(t.Context()); err != nil {
				t.Error(err)
			}
			if _, err := client.GenerateSlide(t.Context(), SlideOptions{Background: solidImage(color.White)}); err != nil {
				t.Error(err)
			}
		}()
	}
	group.Wait()
}
