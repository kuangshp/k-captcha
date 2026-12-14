# k-captcha

Go 字母数字验证码、滑块拼图验证码、文字顺序点选验证码。三种类型各有一个生成方法和一个验证方法，默认内存存储，可通过两个方法的接口接入 Redis 或其他存储。

验证码生成、图片绘制和答案校验由本库实现，不依赖 go-utils、base64Captcha、GoCaptcha、AjCaptcha、go-zero 或 GORM。基础字体和图像绘制使用 `golang.org/x/image`。需要 **Go 1.26+**。

```bash
go get github.com/kuangshp/k-captcha@v0.3.0
```

## 三种验证码

| 类型 | 生成 | 一次性验证 | 默认效果 |
| --- | --- | --- | --- |
| 字母数字 | `GenerateText(ctx)` | `VerifyText(ctx, id, answer)` | 140×46，4位字母数字；可改为纯数字 |
| 滑块拼图 | `GenerateSlide(ctx)` | `VerifySlide(ctx, id, point)` | 310×155背景，48×48透明拼图 |
| 文字点选 | `GenerateClick(ctx)` | `VerifyClick(ctx, id, points)` | 480×320主图显示4个汉字，按提示顺序点击3个 |

返回的图片均为 `data:image/png;base64,...`，可直接设置为网页或 uni-app H5 图片的 `src`；不支持 Data URL 的小程序端需先转为临时图片文件。所有生成方法均不会返回答案或正确横坐标。

字母数字：

![字母数字验证码](docs/images/text.png)

滑块缺口背景及透明拼图（拼图在前端按响应 `y` 放置）：

![滑块背景](docs/images/slide-background.png)
![透明拼图](docs/images/slide-piece.png)

文字主图和顺序提示图：

![文字点选](docs/images/click.png)
![点选顺序](docs/images/click-thumbnail.png)

## 创建与复用

```go
import (
    "context"
    "log"

    captcha "github.com/kuangshp/k-captcha"
)

// 启动时创建一次；各 HTTP 请求共享这个客户端。
client, err := captcha.New(captcha.Config{})
if err != nil {
    log.Fatal(err)
}
ctx := context.Background() // HTTP 处理时使用 r.Context()。
```

`Client`、内存存储均可并发复用。默认每个客户端使用独立内存，不能在生成和验证请求中分别创建新的默认客户端。使用共享 Redis Store 时，不同实例可以交叉生成、验证。

## 后端配置宽高、字体和字号

所有图片尺寸均在后端配置，单位为原图像素。全部字段可以省略，`captcha.New(captcha.Config{})` 即使用默认值：

| 图片 | 宽高配置及默认值 | 字号配置及默认值 | 字体配置及默认值 |
| --- | --- | --- | --- |
| 字母数字 | `Text.Width=140`、`Height=46` | `Text.FontSize=0`：按字符格自动适配 | `Text.FontData`：内嵌 Go Regular |
| 滑块背景 | `Slide.Width=310`、`Height=155` | 图片本身不绘制文字 | 不使用字体 |
| 滑块拼图 | `Slide.PieceSize=48`：48×48 | 图片本身不绘制文字 | 不使用字体 |
| 点选主图 | `Click.Width=480`、`Height=320` | `Click.FontSize=60` | `Click.FontData`：内嵌中文字体 |
| 点选顺序提示图 | `Click.ThumbnailWidth=PointCount*42+12`、`ThumbnailHeight=48`；默认3个目标时138×48 | `Click.ThumbnailFontSize=28` | 与主图共用 `Click.FontData` |

例如在服务启动时一次配置：

```go
client, err := captcha.New(captcha.Config{
    Text: captcha.TextConfig{
        Width:    200,
        Height:   64,
        FontSize: 32,
        // FontData: nil, // 不传使用内嵌字体；传入值为 TTF/OTF 文件字节。
    },
    Slide: captcha.SlideConfig{
        Width:     420,
        Height:    210,
        PieceSize: 56,
    },
    Click: captcha.ClickConfig{
        Width:             360,
        Height:            240,
        FontSize:          40,
        ThumbnailWidth:    180,
        ThumbnailHeight:   64,
        ThumbnailFontSize: 32,
        // FontData: nil, // 主图和提示图共用此字体，省略使用内嵌中文字体。
    },
})
if err != nil {
    return err
}
```

需要换字体时，由调用方读取字体文件后设置对应 `FontData`：

```go
fontBytes, err := os.ReadFile("./my-font.ttf") // 需要导入 os，也支持 OTF 文件。
if err != nil {
    return err
}
client, err := captcha.New(captcha.Config{
    Text:  captcha.TextConfig{FontData: fontBytes},
    Click: captcha.ClickConfig{FontData: fontBytes},
})
```

也可以分别给 Text、Click 传不同的字体。字体需覆盖各自完整题库；默认题库不变时，自定义字体须同时包含相应字母数字和汉字。

- `Text.FontSize=0` 会按 `min(Height, Width/Length)*0.76` 自动适配；默认尺寸约26.6px。显式字号至少8px，且须在字符格内为旋转留白，超出时构造函数返回错误。
- 点选提示图宽高、字号可以独立设置，图片中已经绘制的字不受前端 CSS 的 `font-size` 控制。字号增大时应配合增大画布，无法容纳字形的配置会明确报错。
- 点选响应包含主图 `width`、`height`，以及提示图 `thumbnailWidth`、`thumbnailHeight`；这些值与实际PNG尺寸一致。
- 滑块的弹窗标题、拖动条提示文字属于前端组件，字体由前端设置；库不提供不生效的滑块字体字段。
- 前端可以按需缩放整张图片；点选和拖动提交的坐标仍须还原到后端生成的原图尺寸。

完整可编译的配置示例见 [ExampleConfig_layout](example_test.go)，可运行 `go test -run ExampleConfig_layout -v` 查看实际输出尺寸。

### 字母数字

```go
challenge, err := client.GenerateText(ctx)
if err != nil {
    return err
}
// 发送 challenge 给前端，包括 id、image、width、height、expiresIn。

// 受保护业务入口：answer 是用户填写的文字，id 来自生成响应。
ok, err := client.VerifyText(ctx, challenge.ID, answer)
```

默认不区分大小写，忽略答案首尾空白；长度默认为4。纯数字或区分大小写可配置：

```go
client, err := captcha.New(captcha.Config{
    Text: captcha.TextConfig{
        Alphabet:      "0123456789", // 字母数字可省略此项。
        Length:        6,
        Width:         180,
        CaseSensitive: true,
    },
})
```

### 滑块拼图

```go
challenge, err := client.GenerateSlide(ctx)
if err != nil {
    return err
}
// 前端显示 background，将 piece 初始放在 x=0、y=challenge.Y。
// 拖动结束后按原图比例提交拼图外接矩形左上角坐标。
ok, err := client.VerifySlide(ctx, challenge.ID, captcha.Point{
    X: originalX,
    Y: float64(challenge.Y),
})
```

若原图宽310、显示宽620，拖动距离200显示像素应提交 `x=200*310/620=100`。图片、拼图、纵坐标必须使用同一比例缩放；坐标相对于背景内容区域，而不是页面或带边框的容器。默认容差5个原图像素。

`SlideConfig.Backgrounds` 可传入自行加载的 `[]image.Image`。库在初始化时复制背景，并在生成时随机选取缩放；为空时随机使用随包内嵌的7张预设背景。不会返回未挖缺口的完整原图。

也可以每次生成时单独传背景，不改变复用客户端的全局配置：

```go
challenge, err := client.GenerateSlide(ctx, captcha.SlideOptions{
    Background: myImage, // image.Image，例如由 image.Decode 加载的 PNG/JPEG。
})
```

### 文字顺序点选

```go
challenge, err := client.GenerateClick(ctx)
if err != nil {
    return err
}
// 显示 image 和 thumbnail；提示图从左到右就是点击顺序。
ok, err := client.VerifyClick(ctx, challenge.ID, []captcha.Point{
    {X: firstOriginalX, Y: firstOriginalY},
    {X: secondOriginalX, Y: secondOriginalY},
    {X: thirdOriginalX, Y: thirdOriginalY},
})
```

提交的是主图原始像素坐标，须还原页面缩放。顺序、数量或区域任一错误都会使该挑战失效。中文字体随库内嵌，部署不需要额外安装字体；扩展字库须同时提供覆盖相应字符的 `ClickConfig.FontData`。

### 外部图片和文字：不传使用默认值

`myImage` 的类型是 `image.Image`。先用 `os.Open` 打开自己的图片文件，再通过 `image.Decode` 解码；把解码结果传给 `Backgrounds` 或单次选项的 `Background`。

下面是完整可运行示例，滑块和点选共用一张外部图片：

```go
package main

import (
    "context"
    "flag"
    "fmt"
    "image"
    _ "image/jpeg" // 注册 JPEG 解码器。
    _ "image/png"  // 注册 PNG 解码器。
    "log"
    "os"

    captcha "github.com/kuangshp/k-captcha"
)

func main() {
    path := flag.String("background", "./photo.jpg", "自定义背景文件路径")
    flag.Parse()

    file, err := os.Open(*path)
    if err != nil {
        log.Fatal(err)
    }
    defer file.Close()

    myImage, _, err := image.Decode(file)
    if err != nil {
        log.Fatal(err)
    }

    client, err := captcha.New(captcha.Config{
        Slide: captcha.SlideConfig{
            Backgrounds: []image.Image{myImage},
        },
        Click: captcha.ClickConfig{
            Backgrounds: []image.Image{myImage},
            Characters: "春夏秋冬山川湖海",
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
    // HTTP 项目中将 slide / click 响应给前端，并在生成与验证请求之间复用 client。
}
```

保存为 `main.go`，安装本库后运行：

```bash
go run . -background /path/to/photo.jpg
```

`./photo.jpg` 相对于进程工作目录，也可以传绝对路径。`image.Decode` 根据图片内容识别格式，需像上面那样导入对应解码器；GIF 可额外导入 `_ "image/gif"`。

如果拿到的是文件读取、上传或其他来源的图片字节，用 `bytes.NewReader` 解码即可（需导入 `bytes` 及相应图片解码器）：

```go
myImage, _, err := image.Decode(bytes.NewReader(imageBytes)) // imageBytes 的类型为 []byte。
if err != nil {
    return err
}
```

多张图片分别解码后，传 `[]image.Image{myImage, anotherImage}`，库会随机选取其中一张。固定素材池建议启动时加载一次，`captcha.New` 会复制图片供后续请求使用。

若每次请求的图片、文字不同，完成上面的图片解码后，也可以在生成时传一组可选素材（以下为函数内调用片段）：

```go
slide, err := client.GenerateSlide(ctx, captcha.SlideOptions{
    Background: myImage,
})
click, err := client.GenerateClick(ctx, captcha.ClickOptions{
    Background: myImage,
    Characters: "春夏秋冬",
    // FontData: myFontBytes,
})

// 不传可选参数，或传入零值字段，继续使用全局配置 / 内置默认值。
slide, err = client.GenerateSlide(ctx)
click, err = client.GenerateClick(ctx)
```

- 优先级：**单次非零素材 > 全局配置 > 内置背景 / 题库 / 字体**。图片、题库和字体分别继承，可以只换其中一项。
- 滑块和点选默认共用 `assets/original` 中7张预设：`1.png`～`6.png`、`bg8.png`。通过 `go:embed` 随二进制分发，首次使用时解码一次，生成时随机选择并缩放，不依赖工作目录或远程图片服务。
- 每次最多传一组 `SlideOptions` / `ClickOptions`；原有不带可选参数的调用继续可用，验证方法不变。
- 文字按单个 Unicode 字符抽样，不是词语；会去重。题库至少包含 `CharacterCount` 个不同字符，默认至少4个，默认随机要求点击其中3个。
- 内置字体为默认汉字题库的子集，不能覆盖所有汉字。超出覆盖范围时请传 `FontData`，库会检查完整题库的字形；不会静默生成空白图。
- 图片自动缩放到配置尺寸，点选文字带深色描边以适应亮背景。全局图片初始化时复制；单次图片只在本次调用期间读取，调用期间不要并发修改像素。
- 文件、网络图片和字体由应用加载，库只接收 `image.Image` 和字体字节，不主动访问磁盘或远程地址。无效素材明确返回错误，不会静默改用默认值。

可运行 [外部素材示例](examples/custom)：

```bash
# 不传素材，生成默认滑块和点选。
go run ./examples/custom

# 传自己的 PNG/JPEG/GIF 和题库。
go run ./examples/custom -background /path/to/photo.jpg -characters '春夏秋冬山川湖海'

# 题库超出默认字体时，同时传覆盖这些字的 TTF/OTF。
go run ./examples/custom -background /path/to/photo.png -characters '你好世界' -font /path/to/font.ttf
```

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

## 许可与发布

本库代码采用 [MIT](LICENSE)。中文子集字体单独采用 [SIL OFL 1.1](assets/OFL.txt)，英文字体和预设背景的来源见 [assets](assets/README.md)。AjCaptcha预设背景保留其随附的 [Apache-2.0许可证](assets/LICENSE.aj-captcha)，没有搬入项目业务代码或配置。

通过检查后将源码和版本标签推送至 `https://github.com/kuangshp/k-captcha`。当前版本 `v0.3.0` 补齐后端字号与提示图尺寸配置；已有预设、外部素材和历史版本标签保留。其他项目使用上述 `go get` 命令固定版本。
