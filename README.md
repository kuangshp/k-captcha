# k-captcha

Go 验证码工具库，提供字母数字、滑块拼图、文字顺序点选三种验证码。每种各有一个生成方法和一个验证方法，默认使用内存存储，可通过 `Store` 接口接入 Redis 等外部存储。

需要 **Go 1.26+**：

```bash
go get github.com/kuangshp/k-captcha@v0.5.0
```

验证码生成、图片绘制和答案校验由本库实现，不依赖 go-utils、base64Captcha、GoCaptcha、AjCaptcha、go-zero 或 GORM。基础图像和字体处理使用 `golang.org/x/image`；内置素材的来源见[内置素材来源](#内置素材来源)，许可全文集中保留在 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。

## 开始使用

```go
import (
    "context"
    "errors"

    captcha "github.com/kuangshp/k-captcha"
)

// 在应用启动时创建一次，供后续生成、验证请求复用。
client, err := captcha.New(captcha.Config{})
if err != nil {
    return err
}
ctx := context.Background() // HTTP 请求中使用 r.Context()。
```

以下为业务函数内的调用片段，假定已有上面的 `client` 和当前请求的 `ctx`，错误处理按返回 `error` 的函数展示。生成与验证通常是两个不同的 HTTP 请求，验证时使用客户端提交的挑战ID及答案。

`Client` 和默认内存存储可并发复用。每个默认客户端拥有独立内存，生成后不要重建客户端再验证；多实例部署请注入共享外部存储。

所有图片均返回 PNG Data URL（`data:image/png;base64,...`），网页和 uni-app H5 可直接设置为图片 `src`；不支持 Data URL 的小程序端需先转为临时图片文件。

## 一、字母数字验证码

### 1. 效果图

![字母数字验证码](docs/images/text.png)

默认140×46、4位字母数字，不区分大小写。可配置为纯数字验证码。

### 2. 生成验证码

```go
challenge, err := client.GenerateText(ctx)
if err != nil {
    return err
}
// 将 challenge 返回前端。
```

返回 `TextChallenge`，包含 `id`、`image`、`width`、`height`、`expiresIn`。前端显示 `image` 并保存 `id`，不向前端返回文字答案。

### 3. 验证验证码

`captchaID` 和 `answer` 是当前业务请求中客户端提交的挑战ID与填写内容：

```go
ok, err := client.VerifyText(ctx, captchaID, answer)
if err != nil {
    return err
}
if !ok {
    return errors.New("验证码错误或已失效，请重新获取")
}
// 验证通过，继续登录、注册或发送短信等业务。
```

忽略答案首尾空白；默认不区分大小写，配置 `CaseSensitive: true` 后区分。挑战仅能验证一次，错误答案也会使该挑战失效。

### 4. 参数配置表

在 `captcha.Config.Text` 中设置 `TextConfig`；省略字段使用默认值。

| 参数 | 类型 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `Width` | `int` | `140` | 原图宽度，像素；至少 `Length*18`，最大2048。 |
| `Height` | `int` | `46` | 原图高度，像素；范围32～512。 |
| `FontSize` | `int` | `0` | 0为自动适配：`min(Height, Width/Length)*0.76`；显式字号至少8px，须为字符旋转留白。 |
| `Length` | `int` | `4` | 答案长度，范围1～12。 |
| `Alphabet` | `string` | `"234567890abcdefghjkmnpqrstuvwxyz"` | 候选字符，去重后至少2个，不含空白或控制字符；纯数字可设为 `"0123456789"`。 |
| `CaseSensitive` | `bool` | `false` | 是否区分答案大小写；两种模式都会去除答案首尾空白。 |
| `FontData` | `[]byte` | 内嵌 Go Regular | TTF/OTF文件字节；自定义字体须覆盖完整 `Alphabet`，加载方法见[外部字体加载](#外部字体加载)。 |

例如在启动时创建6位纯数字客户端：

```go
client, err := captcha.New(captcha.Config{
    Text: captcha.TextConfig{
        Width:    240,
        Height:   64,
        FontSize: 28,
        Length:   6,
        Alphabet: "0123456789",
    },
})
if err != nil {
    return err
}
```

## 二、滑块拼图验证码

### 1. 效果图

缺口背景：

![滑块背景](docs/images/slide-background.png)

透明拼图：

![透明拼图](docs/images/slide-piece.png)

默认310×155背景、48×48拼图。默认背景从内嵌的7张预设中随机选择，效果图展示其中一次生成结果。

### 2. 生成验证码

```go
challenge, err := client.GenerateSlide(ctx)
if err != nil {
    return err
}
// 将 challenge 返回前端。
```

返回 `SlideChallenge`，包含 `id`、`background`、`piece`、`width`、`height`、`pieceWidth`、`pieceHeight`、`y`、`expiresIn`。前端显示背景，将拼图初始放在 `x=0`、`y=响应中的y`；不会返回正确横坐标或完整未挖缺口的原图。

需要本次使用自己的图片时，可传一组可选素材：

```go
challenge, err := client.GenerateSlide(ctx, captcha.SlideOptions{
    Background: myImage,
})
if err != nil {
    return err
}
```

`myImage` 是 `image.Image`，完整的读取和解码方法见[外部图片加载](#外部图片加载)。

### 3. 验证验证码

`captchaID`、`originalX`、`originalY` 来自客户端请求。坐标表示拼图外接矩形左上角相对于背景内容区域的位置，单位为原图像素；横向拖动时，Y取生成响应中的 `y`：

```go
ok, err := client.VerifySlide(ctx, captchaID, captcha.Point{
    X: originalX,
    Y: originalY,
})
if err != nil {
    return err
}
if !ok {
    return errors.New("滑块位置错误或已失效，请重新获取")
}
```

图片和拼图在前端按同一比例缩放。若原图宽310、显示宽620，拖动距离200显示像素，应提交 `X=200*310/620=100`。坐标相对于图片内容区域计算，须扣除图片在页面上的偏移及容器边框。

默认容差5个原图像素。挑战仅能验证一次，位置错误也会使该挑战失效。

### 4. 参数配置表

在 `captcha.Config.Slide` 中设置 `SlideConfig`；省略字段使用默认值。

| 参数 | 类型 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `Width` | `int` | `310` | 背景原图宽度，像素；至少 `PieceSize*3`，最大2048。 |
| `Height` | `int` | `155` | 背景原图高度，像素；至少 `PieceSize+16`，最大2048。 |
| `PieceSize` | `int` | `48` | 正方形拼图外接边长，像素；范围32～256。 |
| `Tolerance` | `float64` | `5` | X、Y位置容差，原图像素；0使用默认值，正值不超过 `PieceSize/4`。 |
| `Backgrounds` | `[]image.Image` | 内嵌7张预设 | 全局背景池，生成时随机选择并缩放；初始化时复制像素。 |

`GenerateSlide` 最多接收一组 `SlideOptions`：

| 单次参数 | 类型 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `Background` | `image.Image` | `nil` | 非nil时覆盖本次背景；nil继承全局背景池或内嵌预设，调用期间不要并发修改像素。 |

例如在启动时配置尺寸：

```go
client, err := captcha.New(captcha.Config{
    Slide: captcha.SlideConfig{
        Width:     420,
        Height:    210,
        PieceSize: 56,
        Tolerance: 5,
    },
})
if err != nil {
    return err
}
```

滑块图片本身不绘制文字，因此不使用字体；弹窗标题、拖动条提示文字的字体由前端组件设置。

## 三、文字点选验证码

### 1. 效果图

主图：

![文字点选](docs/images/click.png)

顺序提示图：

![点选顺序](docs/images/click-thumbnail.png)

默认480×320主图显示4个汉字，要求按提示图从左到右的顺序点击其中3个。提示图默认138×48；主图、提示图的宽高和字号可在后端分别设置。

### 2. 生成验证码

```go
challenge, err := client.GenerateClick(ctx)
if err != nil {
    return err
}
// 将 challenge 返回前端。
```

返回 `ClickChallenge`，包含 `id`、`image`、`thumbnail`、`width`、`height`、`thumbnailWidth`、`thumbnailHeight`、`pointCount`、`expiresIn`。前端显示主图和顺序提示图，不返回目标坐标或文字答案。

需要本次换图片、题库时，可传一组可选素材：

```go
challenge, err := client.GenerateClick(ctx, captcha.ClickOptions{
    Background: myImage,
    Characters: "春夏秋冬",
})
if err != nil {
    return err
}
```

`myImage` 的读取见[外部图片加载](#外部图片加载)。若题库超出默认字体覆盖范围，同时传 `FontData`，加载见[外部字体加载](#外部字体加载)。

### 3. 验证验证码

`captchaID` 和 `points` 来自客户端请求，`points` 为按点击顺序排列的 `[]captcha.Point`。坐标相对于主图内容区域，须先还原成原图像素，使用主图的 `width`、`height`，不是提示图尺寸：

```go
ok, err := client.VerifyClick(ctx, captchaID, points)
if err != nil {
    return err
}
if !ok {
    return errors.New("点选顺序或位置错误，或验证码已失效，请重新获取")
}
```

例如默认需要3个坐标，客户端提交的数据形状为：

```json
[
    {"x": 120, "y": 70},
    {"x": 330, "y": 220},
    {"x": 110, "y": 240}
]
```

上面的数值仅展示数据格式，正确位置以本次题图为准。提交数量须等于生成响应的 `pointCount`；顺序、数量或区域任一错误都会使挑战失效，不能用同一ID反复猜测。

### 4. 参数配置表

在 `captcha.Config.Click` 中设置 `ClickConfig`；省略字段使用默认值。

| 参数 | 类型 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `Width` | `int` | `480` | 主图原始宽度，像素；最大2048，需容纳配置的文字布局。 |
| `Height` | `int` | `320` | 主图原始高度，像素；最大2048，需容纳配置的文字布局。 |
| `CharacterCount` | `int` | `4` | 主图文字总数，范围2～9。 |
| `PointCount` | `int` | `3` | 需按顺序点击的文字数，范围1～`CharacterCount`。 |
| `FontSize` | `int` | `60` | 主图字号，原图像素；范围20～128，需为旋转和边缘留白。 |
| `ThumbnailWidth` | `int` | `PointCount*42+12` | 提示图宽度，默认3个目标时为138px；大于12且不超过2048，并须容纳字形。 |
| `ThumbnailHeight` | `int` | `48` | 提示图高度，像素；大于8且不超过512，并须容纳字形。 |
| `ThumbnailFontSize` | `int` | `28` | 提示图字号，像素；范围8～128，需与提示图尺寸匹配。 |
| `Tolerance` | `float64` | `3` | 文字笔画外接区域容差，原图像素；0使用默认值，正值不超过10。 |
| `Characters` | `string` | 内置汉字题库 | 按单个Unicode字符抽样，去重后至少有 `CharacterCount` 个不同字符；具体默认题库见 [click.go](click.go)。 |
| `FontData` | `[]byte` | 内嵌中文字体 | TTF/OTF文件字节，主图与提示图共用；须覆盖完整题库，默认字体为子集，不覆盖所有汉字。 |
| `Backgrounds` | `[]image.Image` | 内嵌7张预设 | 全局背景池，生成时随机选择并缩放；初始化时复制像素。 |

`GenerateClick` 最多接收一组 `ClickOptions`，字段分别继承：

| 单次参数 | 类型 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `Background` | `image.Image` | `nil` | 非nil时覆盖本次主图背景；调用期间不要并发修改像素。 |
| `Characters` | `string` | `""` | 非空时覆盖本次题库，仍需满足文字数量及字体覆盖要求。 |
| `FontData` | `[]byte` | `nil` | 非空时覆盖本次字体；否则使用客户端已解析的字体。 |

例如在启动时配置主图和提示图：

```go
client, err := captcha.New(captcha.Config{
    Click: captcha.ClickConfig{
        Width:             360,
        Height:            240,
        FontSize:          40,
        ThumbnailWidth:    180,
        ThumbnailHeight:   64,
        ThumbnailFontSize: 32,
        Characters:        "春夏秋冬山川湖海",
    },
})
if err != nil {
    return err
}
```

全部字段都可以省略。尺寸与字号不匹配时构造函数返回错误，不会静默截断字形。图片中的字号由后端绘制决定；前端可缩放整张图，CSS的 `font-size` 不会改变已经绘制的字。

## 外部素材加载

素材优先级为 **单次非零选项 → 全局配置 → 内置默认值**，图片、题库、字体逐项继承。内置背景为 `assets/original/1.png`～`6.png`、`bg8.png`，通过 `go:embed` 随二进制分发，首次使用时解码一次，生成时只读原图并写入独立画布。

### 外部图片加载

使用 `go:embed` 将自己的背景图片打包进二进制，再用 `LoadImagesFS` 一次得到可直接配置的背景池。读取、关闭和解码都由库完成，调用方不需要手写 `os.Open` / `image.Decode`，也不需要导入PNG/JPEG/GIF解码器。

先在自己的项目中放入图片，例如：

```text
your-app/
├── main.go
└── assets/
    └── backgrounds/
        └── photo.png
```

完整示例：

```go
package main

import (
    "context"
    "embed"
    "fmt"
    "log"

    captcha "github.com/kuangshp/k-captcha"
)

//go:embed assets/backgrounds/*
var backgroundFiles embed.FS

func main() {
    backgrounds, err := captcha.LoadImagesFS(backgroundFiles)
    if err != nil {
        log.Fatal(err)
    }

    client, err := captcha.New(captcha.Config{
        Slide: captcha.SlideConfig{Backgrounds: backgrounds},
        Click: captcha.ClickConfig{
            Backgrounds: backgrounds,
            Characters:  "春夏秋冬山川湖海",
        },
    })
    if err != nil {
        log.Fatal(err)
    }

    ctx := context.Background()
    slide, err := client.GenerateSlide(ctx)
    if err != nil {
        log.Fatal(err)
    }
    click, err := client.GenerateClick(ctx)
    if err != nil {
        log.Fatal(err)
    }
    fmt.Printf("滑块 %dx%d；点选 %dx%d\n", slide.Width, slide.Height, click.Width, click.Height)
}
```

图片在编译时嵌入，程序运行时不需要原来的图片目录。`//go:embed` 必须由调用项目声明：资源路径相对于该Go包目录，只能使用编译时确定的路径或模式，不能通过运行时变量、绝对路径或 `..` 动态嵌入。参见 [Go embed 文档](https://pkg.go.dev/embed)。

库提供以下两个专用方法，均返回结果和 `error`；传入上面的 `backgroundFiles` 即可加载随二进制分发的图片：

| 方法 | 传入内容 | 返回结果 | 使用场景 |
| --- | --- | --- | --- |
| `LoadImageFS(files, name)` | `embed.FS` 等 `fs.FS` 和单个资源名 | `image.Image` | 从已嵌入的文件系统加载一张图片。 |
| `LoadImagesFS(files, patterns...)` | `fs.FS`；路径参数可省略 | `[]image.Image` | 省略路径时递归查找所有支持的图片；也可指定资源名 / Glob模式筛选子集。 |

单张嵌入图片也可以这样取，用于上文的 `myImage`：

```go
myImage, err := captcha.LoadImageFS(backgroundFiles, "assets/backgrounds/photo.png")
if err != nil {
    return err
}
challenge, err := client.GenerateSlide(ctx, captcha.SlideOptions{Background: myImage})
```

- 支持PNG、JPEG、GIF，依据文件内容识别格式，库负责注册解码器。
- FS资源名使用正斜线相对路径。这些方法不下载HTTP URL；随二进制分发依靠调用方的 `go:embed` 声明。通用 `fs.FS` 接口本身不会自动嵌入图片。
- 省略路径参数时，递归扫描传入文件系统内所有 `.png`、`.jpg`、`.jpeg`、`.gif` 文件（后缀不区分大小写），按完整资源名排序，忽略其他类型的资源。已经通过 `go:embed` 指定背景范围时，无需在加载方法中重复写路径。
- 需要筛选部分图片时仍可使用 `captcha.LoadImagesFS(backgroundFiles, "assets/backgrounds/*.png")`。指定模式时按模式及文件名顺序加载，重叠文件只读取一次，每个模式都必须匹配文件。
- 自动扫描没有找到图片、文件读取或图片解码失败时明确返回错误；指定模式无匹配也会报错，不返回部分素材，不会静默改用预设。
- 建议在启动时加载一次，传给全局配置。已有 `image.Image` 也可继续直接传入，生成方法的素材优先级不变。

可执行的嵌入示例见 [ExampleLoadImagesFS](example_test.go)，运行 `go test -run ExampleLoad -v` 查看实际结果。

### 外部字体加载

字体参数是TTF/OTF文件字节。把字体放入调用项目的 `assets/my-font.ttf`，通过 `go:embed` 声明后直接传给 `FontData`，部署时也无需携带字体目录：

```go
import (
    _ "embed"

    captcha "github.com/kuangshp/k-captcha"
)

//go:embed assets/my-font.ttf
var fontBytes []byte

func newClient() (*captcha.Client, error) {
    return captcha.New(captcha.Config{
        Text:  captcha.TextConfig{FontData: fontBytes},
        Click: captcha.ClickConfig{FontData: fontBytes},
    })
}
```

Text、Click 也可以分别使用不同字体。字体必须覆盖各自完整题库；使用一个文件配置两种验证码时，需要同时覆盖相应字母数字和汉字。单次点选换字体可设置 `ClickOptions.FontData`。

验证码生成接口接收 `image.Image` 和字体字节；`LoadImageFS` / `LoadImagesFS` 封装嵌入图片的加载。库不主动下载远程地址，无效图片、不可见题库或缺字均明确返回错误。

可运行 [外部素材示例](examples/custom)：

```bash
# 使用示例编译时嵌入的背景，生成滑块和点选。
go run ./examples/custom

# 选择内置默认背景。
go run ./examples/custom -background ""

# 选择已嵌入的图片、字体和相应题库；参数是资源名，不是磁盘路径。
go run ./examples/custom -background assets/background.png -characters '春夏秋冬山川湖海' -font assets/font.ttf
```

示例的 `assets/background.png` 和 `assets/font.ttf` 分别复制自库内预设 `assets/original/1.png` 与 `assets/CaptchaSansSC-Semibold.ttf`，来源及许可同下文。更换为自己的素材后重新编译，编译好的程序可在没有这些目录的服务器运行。

三类尺寸的可执行配置示例见 [ExampleConfig_layout](example_test.go)，可运行 `go test -run ExampleConfig_layout -v` 查看实际输出尺寸。

## 通用配置

| 参数 | 类型 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `Store` | `captcha.Store` | 每客户端独立的 `MemoryStore` | 注入外部存储可跨实例验证；接口实现见下文。 |
| `TTL` | `time.Duration` | `2*time.Minute` | 挑战有效期；0使用默认值，负值无效。响应 `expiresIn` 为向上取整的秒数。 |
| `Prefix` | `string` | `"k-captcha"` | 存储键前缀，共用Redis时可按应用或业务区分。 |
| `Text` | `captcha.TextConfig` | 见第一节 | 字母数字验证码配置。 |
| `Slide` | `captcha.SlideConfig` | 见第二节 | 滑块拼图验证码配置。 |
| `Click` | `captcha.ClickConfig` | 见第三节 | 文字点选验证码配置。 |

## 验证语义

- 默认挑战有效期2分钟，可通过 `Config.TTL` 设置；响应 `expiresIn` 单位为秒，向上取整。
- 正确返回 `true, nil`；错误答案、缺失、过期、重复验证返回 `false, nil`。
- 存储故障、取消或损坏的存储数据返回 `false, error`，调用方不得放行。
- 验证会原子消费挑战，**答错也不能继续猜同一道题**，前端应重新获取。
- 生成仅在题图与存储都成功后返回。随机答案、目标位置、验证顺序和标识使用 `crypto/rand`；装饰纹理使用普通随机数。
- `Config.Prefix` 默认 `k-captcha`，共用 Redis 时应按应用或业务设置不同前缀。

在登录、注册、发送短信等**服务端业务入口**执行 Verify；不能接受客户端传来的 `verified=true`。如果先单独验证再调用业务接口，业务服务应自行签发并消费绑定用途、账号或会话的短期一次性凭证。库不负责用户身份、短信发送、业务限流或票据签发，避免把业务规则写进工具包。

本库提供基础图形验证，不承诺商业验证码平台的对抗能力；部署方仍应限制出题与业务请求频率。滑块和点选需要前端交互组件，Go 库不会自动给登录页增加弹窗。

## 自定义存储：只实现两个方法

```go
type Store interface {
    Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
    Take(ctx context.Context, key string) ([]byte, error)
}
```

- `Set`：保存数据及有效期，不保留可被调用方修改的切片引用。
- `Take`：**原子读取并删除**；不存在或过期返回 `nil, nil`，存储故障返回错误。
- 实现须并发安全，不能用独立的 `Get` 和 `Del` 拼接 Take。

默认 `MemoryStore` 无后台协程，无需 Close。过期数据在访问时删除，其余过期条目在后续读写中每分钟清理一次；停止活动后不会主动清理或创建新协程。单进程开发开箱即用，多实例或需跨重启验证时请使用共享外部存储。

### Redis 示例

完整可编译代码及真实 Redis 测试在 [examples/redis](examples/redis)，单独 go.mod，不给核心库强加 Redis 依赖。Redis 6.2+ 可使用 GETDEL：

```go
type RedisStore struct {
    Client *redis.Client
}

func (s RedisStore) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
    return s.Client.Set(ctx, key, value, ttl).Err()
}

func (s RedisStore) Take(ctx context.Context, key string) ([]byte, error) {
    value, err := s.Client.GetDel(ctx, key).Bytes()
    if errors.Is(err, redis.Nil) {
        return nil, nil
    }
    return value, err
}

client, err := captcha.New(captcha.Config{
    Store:  RedisStore{Client: existingRedisClient},
    Prefix: "my-app:captcha",
    TTL:    2 * time.Minute,
})
```

相关导入：`context`、`errors`、`time`、`github.com/redis/go-redis/v9` 和别名 `captcha "github.com/kuangshp/k-captcha"`。Redis连接由应用创建、关闭。旧版Redis可自行通过单键Lua脚本实现原子Take。

## 查看效果和验证

```bash
# 生成三种真实题图到目录，不输出答案。
go run ./examples/basic -out ./captcha-images

# 生成一种题图，打开对应PNG后在同一进程终端输入答案。
go run ./examples/basic -kind text -verify
go run ./examples/basic -kind slide -verify
go run ./examples/basic -kind click -verify

# 代码格式、vet、构建、并发检测与单元测试。
make check

# 在专用测试Redis上验证TTL、跨客户端及并发单次消费；不执行FLUSHDB。
cd examples/redis
CAPTCHA_TEST_REDIS=127.0.0.1:6379 go test -race -v ./...
```

Redis未配置时仅跳过外部集成测试；GitHub Actions 使用专用 Redis 服务实际运行它们。可通过 `go test -bench=Generate -benchmem -run='^$'` 在目标机器测量生成成本。

## 项目接入与协议

本库提供统一的数据结构，能力对应 go-utils 的字母数字、IM 的滑块和 H5 的文字点选，但**不冒充它们的旧 HTTP/AjCaptcha 协议**。接入既有项目时由项目自己的 API、Mapper 适配字段和响应包装；Handler、Logic 仍由项目 `.api` 生成。默认不依赖 AES 或特定 HTTP 框架。

## 内置素材来源

### 中文字体

`assets/CaptchaSansSC-Semibold.ttf` 是Noto Sans SC的静态半粗体子集，字重600，覆盖 `click.go` 的完整默认汉字题库。源字体来自官方 [notofonts/noto-cjk](https://github.com/notofonts/noto-cjk) 的 `Sans2.004` 标签，修改后的字体使用独立名称Captcha Sans SC；字体内部保留版权和许可信息。

- [源文件 NotoSansSC-VF.ttf](https://raw.githubusercontent.com/notofonts/noto-cjk/Sans2.004/Sans/Variable/TTF/Subset/NotoSansSC-VF.ttf)
- 源文件SHA-256：`d68bafcb48a2707749396aa12bbbd833cb70401f3a9a689fd2902c7e0d295964`
- 子集SHA-256：`3f5d1af7c1896331451a5b74584c4a3663a5a7fafec4c57a05f47d2bc53781b6`

字体通过 `go:embed` 内嵌，不要求服务器安装中文字体；默认题库以外的字符请通过 `ClickConfig.FontData` 提供覆盖相应字形的TTF/OTF。SIL OFL 1.1全文见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。

### 英文字体

使用 `golang.org/x/image/font/gofont/goregular` 提供的Go Regular；Bigelow & Holmes版权声明及完整许可见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。

### 预设背景

`assets/original/` 中7张PNG原样收录自IM项目中保留的 [AjCaptcha](https://github.com/anji-plus/captcha) 背景资源：`1.png`～`6.png`、`bg8.png`，原图均为310×155，没有修改原始文件。素材完整性由测试逐个核对SHA-256，随附Apache-2.0许可全文见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。

背景通过 `go:embed` 内嵌，首次使用时解码一次，生成时随机选择并缩放到独立画布；运行时不读取外部目录、不请求远程服务。拼图轮廓、裁切和验证码逻辑仍由本库实现。

## 许可与发布

本库代码采用 [MIT](LICENSE)。英文字体、中文子集字体和预设背景的完整许可及版权声明集中保留在 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)，不再分散放置在assets目录；没有搬入项目业务代码或配置。

通过检查后将源码和版本标签推送至 `https://github.com/kuangshp/k-captcha`。本次源码移除磁盘路径加载方法 `LoadImage`，统一使用 `LoadImageFS` / `LoadImagesFS` 配合 `go:embed`；这是对该方法调用方的破坏性变更，原有调用方需要改用上面的嵌入示例并重新编译。该变更尚未发布，上面的安装命令仍对应已发布的 `v0.5.0`；内置背景与默认字体继续随二进制分发。其他项目使用上述 `go get` 命令固定版本。
