package captcha

import (
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io/fs"
	"os"
)

// LoadImage 按本地文件路径读取并解码PNG/JPEG/GIF，调用方无需手动打开、关闭或注册解码器。
// 相对路径基于当前工作目录；需要随二进制分发的图片请使用LoadImageFS或LoadImagesFS。
func LoadImage(path string) (image.Image, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("captcha: open image %q: %w", path, err)
	}
	return decodeImageFile(file, path)
}

// LoadImageFS 从embed.FS等文件系统读取一张图片，name使用文件系统内的相对资源名。
func LoadImageFS(files fs.FS, name string) (image.Image, error) {
	file, err := files.Open(name)
	if err != nil {
		return nil, fmt.Errorf("captcha: open image %q: %w", name, err)
	}
	return decodeImageFile(file, name)
}

// LoadImagesFS 按资源名或Glob模式批量加载背景，可直接传给SlideConfig/ClickConfig.Backgrounds。
// 每个模式必须至少匹配一个文件；按模式顺序及模式内文件名顺序加载，重叠文件只读取一次。
func LoadImagesFS(files fs.FS, patterns ...string) ([]image.Image, error) {
	if len(patterns) == 0 {
		return nil, errors.New("captcha: at least one image path or pattern is required")
	}
	var images []image.Image
	seen := make(map[string]bool)
	for _, pattern := range patterns {
		matches, err := fs.Glob(files, pattern)
		if err != nil {
			return nil, fmt.Errorf("captcha: match images %q: %w", pattern, err)
		}
		if len(matches) == 0 {
			return nil, fmt.Errorf("captcha: no images match %q: %w", pattern, fs.ErrNotExist)
		}
		for _, name := range matches {
			if seen[name] {
				continue
			}
			img, err := LoadImageFS(files, name)
			if err != nil {
				return nil, err
			}
			images = append(images, img)
			seen[name] = true
		}
	}
	return images, nil
}

// decodeImageFile 统一解码和关闭资源，文件读取与格式错误保留原始错误链。
func decodeImageFile(file fs.File, name string) (image.Image, error) {
	defer file.Close()
	img, _, err := image.Decode(file)
	if err != nil {
		return nil, fmt.Errorf("captcha: decode image %q: %w", name, err)
	}
	return img, nil
}
