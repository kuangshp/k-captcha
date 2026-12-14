package captcha

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	"image/draw"
	"testing"
)

// TestPresetAssets 验证七张指定背景完整内嵌、未被修改且均能解码。
func TestPresetAssets(t *testing.T) {
	expected := map[string]string{
		"1.png":   "50262c20014cfd77ada485fc1af102c07e51f94889d12a6a75f6fd1ea811eca6",
		"2.png":   "74fb11a51c8038e75f82bfae7d4d4ce12dfc13f236d79918e8466b7bcd7933d0",
		"3.png":   "23514f3a8e22b16afc34fba3f8dbdd746d3ab006d702fbe242cad59add251f5a",
		"4.png":   "b83fcbc85058b3473e7c7ff75fcf26ce7dcbca191608ad0d533a6d2662f54c43",
		"5.png":   "9e0e26ac8f84498d86ae53cb665e50dbb779e6df323b39599363647db8c87d12",
		"6.png":   "bc7d2549d5d6afa6c8a584dd81504e5bceb9c32a27ab664622e39311db709e02",
		"bg8.png": "ac952bfcf7d871e1b0e4417910ae4e781d86c404d956e34984e22ab9bb6dc984",
	}
	files, err := presetFiles.ReadDir("assets/original")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != len(expected) {
		t.Fatalf("got %d preset files", len(files))
	}
	for _, file := range files {
		data, err := presetFiles.ReadFile("assets/original/" + file.Name())
		if err != nil {
			t.Fatal(err)
		}
		if fmt.Sprintf("%x", sha256.Sum256(data)) != expected[file.Name()] {
			t.Fatalf("preset changed: %s", file.Name())
		}
	}
	images, err := defaultBackgrounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(images) != 7 {
		t.Fatalf("got %d decoded backgrounds", len(images))
	}
	for _, img := range images {
		if img.Bounds().Dx() != 310 || img.Bounds().Dy() != 155 {
			t.Fatalf("incorrect preset dimensions: %v", img.Bounds())
		}
	}
}

// TestDefaultUsesPresetPixels 默认背景必须确实来自预设池，且生成画布不能修改共享原图。
func TestDefaultUsesPresetPixels(t *testing.T) {
	images, err := defaultBackgrounds()
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		canvas, err := renderBackground(310, 155, nil)
		if err != nil {
			t.Fatal(err)
		}
		matched := false
		for _, img := range images {
			copy := image.NewRGBA(image.Rect(0, 0, 310, 155))
			draw.Draw(copy, copy.Bounds(), img, img.Bounds().Min, draw.Src)
			if bytes.Equal(canvas.Pix, copy.Pix) {
				before := append([]byte(nil), copy.Pix...)
				clear(canvas.Pix)
				draw.Draw(copy, copy.Bounds(), img, img.Bounds().Min, draw.Src)
				if !bytes.Equal(copy.Pix, before) {
					t.Fatal("render mutated shared preset")
				}
				matched = true
				break
			}
		}
		if !matched {
			t.Fatal("default image does not come from preset pool")
		}
	}
	resized, err := renderBackground(480, 320, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resized.Bounds() != image.Rect(0, 0, 480, 320) {
		t.Fatal("point-click preset not resized")
	}
}
