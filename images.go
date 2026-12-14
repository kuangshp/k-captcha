package captcha

import (
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// LoadImageFS 从文件系统读取一张图片，name使用其中的相对资源名。
// 传入编译时声明的embed.FS可让图片随二进制分发，无需部署图片目录。
func LoadImageFS(files fs.FS, name string) (image.Image, error) {
	file, err := files.Open(name)
	if err != nil {
		return nil, fmt.Errorf("captcha: open image %q: %w", name, err)
	}
	return decodeImageFile(file, name)
}

// LoadImagesFS 加载背景池；不传patterns时递归查找PNG/JPG/JPEG/GIF文件，按路径排序。
// 指定资源名或Glob模式时，每个模式必须匹配文件，按模式及文件名顺序加载并去重。
// 需要背景随二进制分发时，files必须使用调用方编译时声明的embed.FS。
func LoadImagesFS(files fs.FS, patterns ...string) ([]image.Image, error) {
	var names []string
	if len(patterns) == 0 {
		err := fs.WalkDir(files, ".", func(name string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				return nil
			}
			switch strings.ToLower(path.Ext(name)) {
			case ".png", ".jpg", ".jpeg", ".gif":
				names = append(names, name)
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("captcha: scan images: %w", err)
		}
		if len(names) == 0 {
			return nil, fmt.Errorf("captcha: no supported images found: %w", fs.ErrNotExist)
		}
		slices.Sort(names)
	} else {
		for _, pattern := range patterns {
			matches, err := fs.Glob(files, pattern)
			if err != nil {
				return nil, fmt.Errorf("captcha: match images %q: %w", pattern, err)
			}
			if len(matches) == 0 {
				return nil, fmt.Errorf("captcha: no images match %q: %w", pattern, fs.ErrNotExist)
			}
			names = append(names, matches...)
		}
	}
	var images []image.Image
	seen := make(map[string]bool)
	for _, name := range names {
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
