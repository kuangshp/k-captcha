package captcha

import (
	"image/color"
	"testing"

	"golang.org/x/image/font/gofont/goregular"
)

// TestConfiguredDimensions 验证三类原图、拼图和提示图均按后端配置实际生成，并可跨实例验证。
func TestConfiguredDimensions(t *testing.T) {
	client, store := newTestClient(t, Config{
		Text:  TextConfig{Width: 200, Height: 64, FontSize: 32, FontData: goregular.TTF},
		Slide: SlideConfig{Width: 420, Height: 210, PieceSize: 56},
		Click: ClickConfig{Width: 360, Height: 240, FontSize: 40, ThumbnailWidth: 180, ThumbnailHeight: 64, ThumbnailFontSize: 32},
	})
	verifier, err := New(Config{Store: store})
	if err != nil {
		t.Fatal(err)
	}
	text, err := client.GenerateText(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	decodeImage(t, text.Image, 200, 64)
	if text.Width != 200 || text.Height != 64 {
		t.Fatal("incorrect text dimensions metadata")
	}
	answer := store.challenge(t, client, "text", text.ID).Answer
	if ok, err := verifier.VerifyText(t.Context(), text.ID, answer); !ok || err != nil {
		t.Fatalf("text: %v %v", ok, err)
	}
	slide, err := client.GenerateSlide(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	decodeImage(t, slide.Background, 420, 210)
	decodeImage(t, slide.Piece, 56, 56)
	if slide.Width != 420 || slide.Height != 210 || slide.PieceWidth != 56 || slide.PieceHeight != 56 {
		t.Fatal("incorrect slide dimensions metadata")
	}
	position := store.challenge(t, client, "slide", slide.ID).Position
	if ok, err := verifier.VerifySlide(t.Context(), slide.ID, position); !ok || err != nil {
		t.Fatalf("slide: %v %v", ok, err)
	}
	click, err := client.GenerateClick(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	decodeImage(t, click.Image, 360, 240)
	decodeImage(t, click.Thumbnail, 180, 64)
	if click.Width != 360 || click.Height != 240 || click.ThumbnailWidth != 180 || click.ThumbnailHeight != 64 {
		t.Fatal("incorrect click dimensions metadata")
	}
	points := targetPoints(store.challenge(t, client, "click", click.ID))
	if ok, err := verifier.VerifyClick(t.Context(), click.ID, points); !ok || err != nil {
		t.Fatalf("click: %v %v", ok, err)
	}
}

// TestTextFontSizeAffectsPixels 显式字号需实际改变文字笔画面积，而非只保存配置。
func TestTextFontSizeAffectsPixels(t *testing.T) {
	counts := make([]int, 2)
	for i, size := range []int{16, 32} {
		client, _ := newTestClient(t, Config{Text: TextConfig{Width: 240, Height: 80, FontSize: size, Alphabet: "AB"}})
		challenge, err := client.GenerateText(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		img := decodeImage(t, challenge.Image, 240, 80)
		for y := 0; y < 80; y++ {
			for x := 0; x < 240; x++ {
				pixel := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
				if pixel.R < 110 && pixel.G < 110 && pixel.B < 130 {
					counts[i]++
				}
			}
		}
	}
	if counts[0] == 0 || counts[1] <= counts[0]*2 {
		t.Fatalf("font size did not change glyph area: %v", counts)
	}
}

// TestThumbnailDefaultAndCustomFont 验证提示图默认值及自定义英文字体与字号能共同生效。
func TestThumbnailDefaultAndCustomFont(t *testing.T) {
	client, _ := newTestClient(t, Config{})
	defaultClick, err := client.GenerateClick(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if defaultClick.ThumbnailWidth != 138 || defaultClick.ThumbnailHeight != 48 {
		t.Fatal("thumbnail defaults changed")
	}
	client, _ = newTestClient(t, Config{Click: ClickConfig{
		Characters: "ABCD", FontData: goregular.TTF, FontSize: 36,
		ThumbnailWidth: 210, ThumbnailHeight: 72, ThumbnailFontSize: 40,
	}})
	challenge, err := client.GenerateClick(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	decodeImage(t, challenge.Thumbnail, 210, 72)
}

// TestInvalidFontLayouts 构造边界拒绝无法容纳字形的画布，避免生成被截断的挑战。
func TestInvalidFontLayouts(t *testing.T) {
	for _, config := range []Config{
		{Text: TextConfig{FontSize: -1}}, {Text: TextConfig{FontSize: 7}}, {Text: TextConfig{FontSize: 40}},
		{Click: ClickConfig{ThumbnailWidth: 20}}, {Click: ClickConfig{ThumbnailHeight: 10}},
		{Click: ClickConfig{ThumbnailFontSize: -1}}, {Click: ClickConfig{ThumbnailFontSize: 60}},
		{Click: ClickConfig{ThumbnailWidth: 2049}}, {Click: ClickConfig{ThumbnailHeight: 513}},
	} {
		if _, err := New(config); err == nil {
			t.Fatalf("unusable font layout accepted: %+v", config)
		}
	}
}
