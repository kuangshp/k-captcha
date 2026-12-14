# 中文字体

`CaptchaSansSC-Semibold.ttf` 是 Noto Sans SC 的静态半粗体子集，字重600，覆盖 `click.go` 的完整默认汉字题库。源字体来自官方 [notofonts/noto-cjk](https://github.com/notofonts/noto-cjk)，固定标签 `Sans2.004`，采用随附 `OFL.txt` 的 SIL OFL 1.1 许可。字体内部保留版权和许可信息，修改后的字体使用独立名称 Captcha Sans SC。

- [源文件 NotoSansSC-VF.ttf](https://raw.githubusercontent.com/notofonts/noto-cjk/Sans2.004/Sans/Variable/TTF/Subset/NotoSansSC-VF.ttf)
- 源文件 SHA-256：`d68bafcb48a2707749396aa12bbbd833cb70401f3a9a689fd2902c7e0d295964`
- 子集 SHA-256：`3f5d1af7c1896331451a5b74584c4a3663a5a7fafec4c57a05f47d2bc53781b6`

运行时通过 go:embed 内嵌，不要求服务器安装中文字体。默认题库以外的字符请通过 `ClickConfig.FontData` 提供有对应字形的 TTF/OTF；初始化会逐字检查覆盖情况。

英文字体使用 `golang.org/x/image/font/gofont/goregular` 提供的 Go Regular，见 `Go-Fonts-LICENSE.txt`。验证码背景和拼图轮廓由本库代码绘制，不使用外部图片服务或第三方照片。
