package captcha

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"testing"
	"testing/fstest"
)

// imageFixture 创建三种真实编码数据，验证调用方不注册解码器也能加载。
func imageFixture(t *testing.T, format string, width int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, 9))
	for y := 0; y < 9; y++ {
		for x := 0; x < width; x++ {
			img.SetRGBA(x, y, color.RGBA{60, 120, 180, 255})
		}
	}
	var output bytes.Buffer
	var err error
	switch format {
	case "png":
		err = png.Encode(&output, img)
	case "jpeg":
		err = jpeg.Encode(&output, img, nil)
	case "gif":
		err = gif.Encode(&output, img, nil)
	default:
		t.Fatalf("unsupported fixture: %s", format)
	}
	if err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}

// TestImageLoaders 验证本地绝对/相对路径及fs.FS中三种格式均能直接加载。
func TestImageLoaders(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	for _, format := range []string{"png", "jpeg", "gif"} {
		data := imageFixture(t, format, 8)
		name := "image." + format
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{name, filepath.Join(dir, name)} {
			img, err := LoadImage(name)
			if err != nil {
				t.Fatal(err)
			}
			if img.Bounds() != image.Rect(0, 0, 8, 9) {
				t.Fatalf("incorrect decoded dimensions: %v", img.Bounds())
			}
		}
		files := fstest.MapFS{"assets/" + name: &fstest.MapFile{Data: data}}
		img, err := LoadImageFS(files, "assets/"+name)
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds() != image.Rect(0, 0, 8, 9) {
			t.Fatal("FS decoder returned wrong dimensions")
		}
	}
}

// TestBatchImageLoader 验证路径/Glob、多格式、稳定顺序及重叠模式去重。
func TestBatchImageLoader(t *testing.T) {
	files := fstest.MapFS{
		"backgrounds/a.png": &fstest.MapFile{Data: imageFixture(t, "png", 8)},
		"backgrounds/b.jpg": &fstest.MapFile{Data: imageFixture(t, "jpeg", 10)},
		"backgrounds/c.gif": &fstest.MapFile{Data: imageFixture(t, "gif", 12)},
	}
	images, err := LoadImagesFS(files, "backgrounds/b.jpg", "backgrounds/*", "backgrounds/a.png")
	if err != nil {
		t.Fatal(err)
	}
	if len(images) != 3 {
		t.Fatalf("got %d images", len(images))
	}
	for i, width := range []int{10, 8, 12} {
		if images[i].Bounds().Dx() != width {
			t.Fatalf("incorrect order at %d: %v", i, images[i].Bounds())
		}
	}
	client, store := newTestClient(t, Config{Slide: SlideConfig{Backgrounds: images}, Click: ClickConfig{Backgrounds: images}})
	slide, err := client.GenerateSlide(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := client.VerifySlide(t.Context(), slide.ID, store.challenge(t, client, "slide", slide.ID).Position); !ok || err != nil {
		t.Fatalf("loaded slide: %v %v", ok, err)
	}
	click, err := client.GenerateClick(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := client.VerifyClick(t.Context(), click.ID, targetPoints(store.challenge(t, client, "click", click.ID))); !ok || err != nil {
		t.Fatalf("loaded click: %v %v", ok, err)
	}
}

// TestImageLoadingErrors 读取、格式及匹配错误明确返回，不生成部分素材或静默走预设。
func TestImageLoadingErrors(t *testing.T) {
	files := fstest.MapFS{"bad.txt": &fstest.MapFile{Data: []byte("not an image")}, "ok.png": &fstest.MapFile{Data: imageFixture(t, "png", 8)}}
	if _, err := LoadImage(filepath.Join(t.TempDir(), "missing.png")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing local file: %v", err)
	}
	if _, err := LoadImageFS(files, "missing.png"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing FS image: %v", err)
	}
	if _, err := LoadImageFS(files, "bad.txt"); !errors.Is(err, image.ErrFormat) {
		t.Fatalf("invalid image: %v", err)
	}
	if _, err := LoadImagesFS(fstest.MapFS{}); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("empty image file system: %v", err)
	}
	if _, err := LoadImagesFS(files, "["); !errors.Is(err, path.ErrBadPattern) {
		t.Fatalf("invalid pattern: %v", err)
	}
	if images, err := LoadImagesFS(files, "*.jpg"); images != nil || !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("unmatched pattern: %v", err)
	}
	if images, err := LoadImagesFS(files, "ok.png", "bad.txt"); images != nil || err == nil {
		t.Fatal("partially loaded pool returned")
	}
	if images, err := LoadImagesFS(files, "ok.png", "missing.png"); images != nil || !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("missing file silently ignored")
	}
}

// TestAutomaticImageDiscovery 不传路径时递归加载全部图片，忽略其他资源并识别大写后缀。
func TestAutomaticImageDiscovery(t *testing.T) {
	files := fstest.MapFS{
		"README.md":             &fstest.MapFile{Data: []byte("not an image")},
		"assets/font.ttf":       &fstest.MapFile{Data: []byte("font")},
		"assets/nested/a.png":   &fstest.MapFile{Data: imageFixture(t, "png", 8)},
		"assets/y.GIF":          &fstest.MapFile{Data: imageFixture(t, "gif", 12)},
		"assets/z.JPEG":         &fstest.MapFile{Data: imageFixture(t, "jpeg", 10)},
		"assets/bracket[1].JPG": &fstest.MapFile{Data: imageFixture(t, "jpeg", 14)},
	}
	images, err := LoadImagesFS(files)
	if err != nil {
		t.Fatal(err)
	}
	if len(images) != 4 {
		t.Fatalf("got %d discovered images", len(images))
	}
	for i, width := range []int{14, 8, 12, 10} {
		if images[i].Bounds().Dx() != width {
			t.Fatalf("incorrect discovery order at %d", i)
		}
	}
	// 仍可通过原来的路径参数只加载指定子集。
	selected, err := LoadImagesFS(files, "assets/z.JPEG")
	if err != nil || len(selected) != 1 || selected[0].Bounds().Dx() != 10 {
		t.Fatalf("explicit selection changed: %v", err)
	}
	if _, err := LoadImagesFS(fstest.MapFS{"README.md": &fstest.MapFile{Data: []byte("only documentation")}}); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("no image files: %v", err)
	}
	if images, err := LoadImagesFS(fstest.MapFS{"a.png": &fstest.MapFile{Data: imageFixture(t, "png", 8)}, "b.png": &fstest.MapFile{Data: []byte("bad image")}}); images != nil || !errors.Is(err, image.ErrFormat) {
		t.Fatal("bad discovered image silently ignored")
	}
	if _, err := LoadImagesFS(failingImageFS{}); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("scan error not preserved: %v", err)
	}
}

type failingImageFS struct{} // 模拟无法读取根目录的文件系统。

// Open 返回真实文件系统可能产生的权限错误。
func (failingImageFS) Open(string) (fs.File, error) { return nil, fs.ErrPermission }

type trackedFS struct {
	fs.FS
	closed int
} // 记录解码后的资源关闭情况。
type trackedFile struct {
	fs.File
	owner *trackedFS
} // 包装真实fs.File以观察Close。

// Open 为测试中的真实文件增加关闭记录。
func (s *trackedFS) Open(name string) (fs.File, error) {
	file, err := s.FS.Open(name)
	if err != nil {
		return nil, err
	}
	return &trackedFile{File: file, owner: s}, nil
}

// Close 记录资源被关闭并保留底层关闭行为。
func (f *trackedFile) Close() error { f.owner.closed++; return f.File.Close() }

// TestLoaderClosesFiles 成功及解码失败都必须关闭打开的资源。
func TestLoaderClosesFiles(t *testing.T) {
	files := &trackedFS{FS: fstest.MapFS{"ok.png": &fstest.MapFile{Data: imageFixture(t, "png", 8)}, "bad.txt": &fstest.MapFile{Data: []byte("invalid")}}}
	if _, err := LoadImageFS(files, "ok.png"); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadImageFS(files, "bad.txt"); err == nil {
		t.Fatal("invalid image accepted")
	}
	if files.closed != 2 {
		t.Fatalf("closed %d files", files.closed)
	}
}
