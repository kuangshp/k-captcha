package captcha

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type recordingStore struct {
	MemoryStore                   // 使用真实内存的 TTL 和原子消费语义。
	mu          sync.Mutex        // 保护测试专用的出题记录。
	values      map[string][]byte // 模拟服务端保存的数据，绝不进入公开响应。
}

// Set 捕获服务端答案，仅供测试构造真实用户操作。
func (s *recordingStore) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	s.mu.Lock()
	if s.values == nil {
		s.values = make(map[string][]byte)
	}
	s.values[key] = append([]byte(nil), value...)
	s.mu.Unlock()
	return s.MemoryStore.Set(ctx, key, value, ttl)
}

// newTestClient 为每个用例提供互相隔离的客户端与可观察存储。
func newTestClient(t *testing.T, config Config) (*Client, *recordingStore) {
	t.Helper()
	store := &recordingStore{}
	config.Store = store
	client, err := New(config)
	if err != nil {
		t.Fatal(err)
	}
	return client, store
}

// challenge 读取仅在测试存储中保存的正确答案，不消费真实挑战。
func (s *recordingStore) challenge(t *testing.T, client *Client, kind, id string) storedChallenge {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	var data storedChallenge
	if err := json.Unmarshal(s.values[client.prefix+":"+kind+":"+id], &data); err != nil {
		t.Fatal(err)
	}
	return data
}

// decodeImage 验证公开响应确实是可解码的 PNG，而不是占位内容。
func decodeImage(t *testing.T, value string, width, height int) image.Image {
	t.Helper()
	const prefix = "data:image/png;base64,"
	if !strings.HasPrefix(value, prefix) {
		t.Fatal("not a PNG Data URL")
	}
	data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(value, prefix))
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(strings.NewReader(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != width || img.Bounds().Dy() != height {
		t.Fatalf("dimensions: %v", img.Bounds())
	}
	return img
}

// TestTextWorkflow 覆盖真实题图、纯数字配置、大小写处理及错误答案单次消费。
func TestTextWorkflow(t *testing.T) {
	for _, sensitive := range []bool{false, true} {
		client, store := newTestClient(t, Config{Text: TextConfig{Alphabet: "abcd", CaseSensitive: sensitive}})
		challenge, err := client.GenerateText(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		decodeImage(t, challenge.Image, 140, 46)
		stored := store.challenge(t, client, "text", challenge.ID)
		if len(stored.Answer) != 4 || challenge.ExpiresIn != 120 {
			t.Fatal("unexpected defaults")
		}
		ok, err := client.VerifyText(t.Context(), challenge.ID, " "+strings.ToUpper(stored.Answer)+" ")
		if err != nil || ok == sensitive {
			t.Fatalf("case handling: %v %v", ok, err)
		}
		ok, err = client.VerifyText(t.Context(), challenge.ID, stored.Answer)
		if err != nil || ok {
			t.Fatalf("challenge replay: %v %v", ok, err)
		}
	}
	client, store := newTestClient(t, Config{Text: TextConfig{Alphabet: "0123456789", Length: 6, Width: 180}})
	challenge, err := client.GenerateText(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	stored := store.challenge(t, client, "text", challenge.ID)
	if len(stored.Answer) != 6 || strings.Trim(stored.Answer, "0123456789") != "" {
		t.Fatalf("not six digits: %q", stored.Answer)
	}
	ok, err := client.VerifyText(t.Context(), challenge.ID, stored.Answer)
	if err != nil || !ok {
		t.Fatalf("correct text: %v %v", ok, err)
	}
	// 通过持久化边界写入含前导零的真实文本答案，不允许转数字丢零。
	id, err := client.save(t.Context(), storedChallenge{Kind: "text", Answer: "012345"})
	if err != nil {
		t.Fatal(err)
	}
	ok, err = client.VerifyText(t.Context(), id, "012345")
	if err != nil || !ok {
		t.Fatalf("leading zero lost: %v %v", ok, err)
	}
}

// TestTextPreservesConfiguredAlphabet 不区分大小写只作用于验证，不改变配置要求的出题字形。
func TestTextPreservesConfiguredAlphabet(t *testing.T) {
	client, store := newTestClient(t, Config{Text: TextConfig{Alphabet: "ABCD"}})
	challenge, err := client.GenerateText(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	answer := store.challenge(t, client, "text", challenge.ID).Answer
	if strings.Trim(answer, "ABCD") != "" {
		t.Fatalf("configured alphabet changed: %q", answer)
	}
	if ok, err := client.VerifyText(t.Context(), challenge.ID, strings.ToLower(answer)); !ok || err != nil {
		t.Fatalf("case-insensitive verification: %v %v", ok, err)
	}
}

// TestSlidePixels 检查真实裁切像素、透明轮廓、非零原图起点及初始化后的背景副本。
func TestSlidePixels(t *testing.T) {
	src := image.NewRGBA(image.Rect(17, 29, 327, 184))
	for y := 29; y < 184; y++ {
		for x := 17; x < 327; x++ {
			src.SetRGBA(x, y, color.RGBA{uint8(x % 255), uint8(y), 170, 255})
		}
	}
	client, store := newTestClient(t, Config{Slide: SlideConfig{Backgrounds: []image.Image{src}}})
	// 修改调用方图像不应改变客户端已经初始化的背景。
	src.SetRGBA(17, 29, color.RGBA{255, 0, 0, 255})
	challenge, err := client.GenerateSlide(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	bg := decodeImage(t, challenge.Background, 310, 155)
	piece := decodeImage(t, challenge.Piece, 48, 48)
	stored := store.challenge(t, client, "slide", challenge.ID)
	_, _, _, cornerAlpha := piece.At(0, 0).RGBA()
	if cornerAlpha != 0 {
		t.Fatal("piece must have transparent corners")
	}
	x, y := int(stored.Position.X), int(stored.Position.Y)
	if y != challenge.Y || x < 48 || x+48 > 310 || y+48 > 155 {
		t.Fatal("piece outside background")
	}
	const px, py = 24, 24
	got := color.RGBAModel.Convert(piece.At(px, py)).(color.RGBA)
	expected := color.RGBA{uint8((x + px + 17) % 255), uint8(y + py + 29), 170, 255}
	if got != expected {
		t.Fatalf("piece pixels differ: %v != %v", got, expected)
	}
	if color.RGBAModel.Convert(bg.At(x+px, y+py)) == expected {
		t.Fatal("gap was not cut")
	}
	if color.RGBAModel.Convert(bg.At(0, 0)) != (color.RGBA{17, 29, 170, 255}) {
		t.Fatal("background not copied or origin not normalized")
	}
	// 可见 Y 与拖动 X 均按原始图像像素提交。
	ok, err := client.VerifySlide(t.Context(), challenge.ID, Point{X: stored.Position.X + 4.5, Y: stored.Position.Y})
	if err != nil || !ok {
		t.Fatalf("valid slide: %v %v", ok, err)
	}
	ok, err = client.VerifySlide(t.Context(), challenge.ID, stored.Position)
	if err != nil || ok {
		t.Fatalf("slide replay: %v %v", ok, err)
	}
}

// TestSlideWrongPosition 消费错误位置、纵坐标错误及非有限坐标，不能保留挑战供猜测。
func TestSlideWrongPosition(t *testing.T) {
	for _, wrong := range []Point{{X: -1, Y: -1}, {X: math.NaN()}, {X: math.Inf(1)}, {Y: math.Inf(-1)}} {
		client, store := newTestClient(t, Config{})
		challenge, err := client.GenerateSlide(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		ok, err := client.VerifySlide(t.Context(), challenge.ID, wrong)
		if err != nil || ok {
			t.Fatalf("wrong position accepted: %v %v", ok, err)
		}
		correct := store.challenge(t, client, "slide", challenge.ID).Position
		ok, err = client.VerifySlide(t.Context(), challenge.ID, correct)
		if err != nil || ok {
			t.Fatal("wrong answer was not consumed")
		}
	}
}

// targetPoints 以各文字笔画区域中心模拟按提示依次点选。
func targetPoints(stored storedChallenge) []Point {
	points := make([]Point, len(stored.Targets))
	for i, area := range stored.Targets {
		points[i] = Point{X: (area.MinX + area.MaxX) / 2, Y: (area.MinY + area.MaxY) / 2}
	}
	return points
}

// TestClickWorkflow 验证题图和提示图、目标区域边缘留白、正确顺序和单次消费。
func TestClickWorkflow(t *testing.T) {
	client, store := newTestClient(t, Config{})
	for range 8 {
		challenge, err := client.GenerateClick(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		decodeImage(t, challenge.Image, 480, 320)
		decodeImage(t, challenge.Thumbnail, 138, 48)
		stored := store.challenge(t, client, "click", challenge.ID)
		if challenge.PointCount != 3 || len(stored.Targets) != 3 {
			t.Fatal("unexpected target count")
		}
		for _, area := range stored.Targets {
			if area.MaxX <= area.MinX || area.MaxY <= area.MinY || area.MinX < 8 || area.MinY < 8 || area.MaxX > 472 || area.MaxY > 312 {
				t.Fatalf("empty or clipped target: %+v", area)
			}
		}
		ok, err := client.VerifyClick(t.Context(), challenge.ID, targetPoints(stored))
		if err != nil || !ok {
			t.Fatalf("correct click: %v %v", ok, err)
		}
		ok, err = client.VerifyClick(t.Context(), challenge.ID, targetPoints(stored))
		if err != nil || ok {
			t.Fatalf("click replay: %v %v", ok, err)
		}
	}
}

// TestClickRejectsWrongAnswers 区分点选顺序、数量及图片外坐标，错误后不能再使用正确答案。
func TestClickRejectsWrongAnswers(t *testing.T) {
	for _, kind := range []string{"order", "count", "outside", "nan"} {
		t.Run(kind, func(t *testing.T) {
			client, store := newTestClient(t, Config{})
			challenge, err := client.GenerateClick(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			correct := targetPoints(store.challenge(t, client, "click", challenge.ID))
			wrong := append([]Point(nil), correct...)
			switch kind {
			case "order":
				wrong[0], wrong[1] = wrong[1], wrong[0]
			case "count":
				wrong = wrong[:2]
			case "outside":
				wrong[0] = Point{X: 480, Y: 320}
			case "nan":
				wrong[0].Y = math.NaN()
			}
			ok, err := client.VerifyClick(t.Context(), challenge.ID, wrong)
			if err != nil || ok {
				t.Fatalf("wrong click: %v %v", ok, err)
			}
			ok, err = client.VerifyClick(t.Context(), challenge.ID, correct)
			if err != nil || ok {
				t.Fatal("wrong answer was not consumed")
			}
		})
	}
}

// TestSharedStoreAndIsolation 验证跨客户端共享及键前缀、验证码类型之间的隔离。
func TestSharedStoreAndIsolation(t *testing.T) {
	creator, store := newTestClient(t, Config{})
	verifier, err := New(Config{Store: store, Slide: SlideConfig{Tolerance: 1}})
	if err != nil {
		t.Fatal(err)
	}
	challenge, err := creator.GenerateSlide(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	correct := store.challenge(t, creator, "slide", challenge.ID).Position
	if ok, err := verifier.VerifyText(t.Context(), challenge.ID, "anything"); ok || err != nil {
		t.Fatal("cross type verification")
	}
	other, err := New(Config{Store: store, Prefix: "another-app"})
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := other.VerifySlide(t.Context(), challenge.ID, correct); ok || err != nil {
		t.Fatal("cross namespace verification")
	}
	correct.X += 4 // 应使用生成时存储的 5px 容差，而不是当前客户端的 1px。
	if ok, err := verifier.VerifySlide(t.Context(), challenge.ID, correct); !ok || err != nil {
		t.Fatalf("shared verification: %v %v", ok, err)
	}
}

// TestConcurrentConsumption 通过真实验证方法并发提交同一挑战，最多一个请求成功。
func TestConcurrentConsumption(t *testing.T) {
	client, store := newTestClient(t, Config{})
	challenge, err := client.GenerateText(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	answer := store.challenge(t, client, "text", challenge.ID).Answer
	var accepted atomic.Int32
	var group sync.WaitGroup
	for range 64 {
		group.Add(1)
		go func() {
			defer group.Done()
			ok, err := client.VerifyText(t.Context(), challenge.ID, answer)
			if err != nil {
				t.Error(err)
			}
			if ok {
				accepted.Add(1)
			}
		}()
	}
	group.Wait()
	if accepted.Load() != 1 {
		t.Fatalf("accepted %d times", accepted.Load())
	}
}

// TestConcurrentGeneration 检查字体、背景及配置在复用客户端时不存在数据竞争。
func TestConcurrentGeneration(t *testing.T) {
	client, _ := newTestClient(t, Config{})
	var group sync.WaitGroup
	for range 6 {
		group.Add(1)
		go func() {
			defer group.Done()
			if _, err := client.GenerateText(t.Context()); err != nil {
				t.Error(err)
			}
			if _, err := client.GenerateSlide(t.Context()); err != nil {
				t.Error(err)
			}
			if _, err := client.GenerateClick(t.Context()); err != nil {
				t.Error(err)
			}
		}()
	}
	group.Wait()
}

type failingStore struct {
	err   error
	value []byte
}                                                                               // 模拟外部存储故障或损坏数据。
func (s failingStore) Set(context.Context, string, []byte, time.Duration) error { return s.err }          // 返回写入错误。
func (s failingStore) Take(context.Context, string) ([]byte, error)             { return s.value, s.err } // 返回读取错误或原始数据。

// TestStoreFailures 存储错误保持可识别，且任何故障均不得返回成功验证。
func TestStoreFailures(t *testing.T) {
	failure := errors.New("store offline")
	client, err := New(Config{Store: failingStore{err: failure}})
	if err != nil {
		t.Fatal(err)
	}
	if result, err := client.GenerateText(t.Context()); result != nil || !errors.Is(err, failure) {
		t.Fatalf("save error hidden: %v", err)
	}
	if result, err := client.GenerateSlide(t.Context()); result != nil || !errors.Is(err, failure) {
		t.Fatalf("save error hidden: %v", err)
	}
	if result, err := client.GenerateClick(t.Context()); result != nil || !errors.Is(err, failure) {
		t.Fatalf("save error hidden: %v", err)
	}
	id := strings.Repeat("a", 64)
	if ok, err := client.VerifyText(t.Context(), id, "x"); ok || !errors.Is(err, failure) {
		t.Fatalf("read error hidden: %v", err)
	}
	for _, raw := range []string{"not json", `{"Kind":"wrong"}`} {
		client, err := New(Config{Store: failingStore{value: []byte(raw)}})
		if err != nil {
			t.Fatal(err)
		}
		if ok, err := client.VerifyText(t.Context(), id, "x"); ok || err == nil {
			t.Fatal("corrupt data accepted")
		}
	}
}

// TestInvalidIDsAndCancellation 在请求边界处理无效标识与取消，不把故障当作验证成功。
func TestInvalidIDsAndCancellation(t *testing.T) {
	client, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := client.store.(*MemoryStore); !ok {
		t.Fatal("memory store is not the default")
	}
	for _, id := range []string{"", "../key", strings.Repeat("z", 64), strings.Repeat("a", 64)} {
		if ok, err := client.VerifyText(t.Context(), id, "x"); ok || err != nil {
			t.Fatal("invalid text ID")
		}
		if ok, err := client.VerifySlide(t.Context(), id, Point{}); ok || err != nil {
			t.Fatal("invalid slide ID")
		}
		if ok, err := client.VerifyClick(t.Context(), id, nil); ok || err != nil {
			t.Fatal("invalid click ID")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := client.GenerateText(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := client.GenerateSlide(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := client.GenerateClick(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := client.VerifyText(ctx, "", ""); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

// TestConfigurationRejectsInvalidInputs 覆盖字体缺字、不可见题库、数量和图片容量限制。
func TestConfigurationRejectsInvalidInputs(t *testing.T) {
	for _, config := range []Config{
		{TTL: -time.Second},
		{Text: TextConfig{Length: -1}}, {Text: TextConfig{Length: 13}},
		{Text: TextConfig{Alphabet: "a"}}, {Text: TextConfig{Alphabet: "a b"}},
		{Text: TextConfig{FontData: []byte("not a font")}},
		{Slide: SlideConfig{Width: 60}}, {Slide: SlideConfig{Tolerance: math.NaN()}},
		{Slide: SlideConfig{Backgrounds: []image.Image{nil}}},
		{Click: ClickConfig{PointCount: 5}}, {Click: ClickConfig{CharacterCount: 10}},
		{Click: ClickConfig{Width: 100}}, {Click: ClickConfig{Characters: "ABC春"}},
		{Click: ClickConfig{Characters: "春夏秋"}}, {Click: ClickConfig{Tolerance: -1}},
	} {
		if _, err := New(config); err == nil {
			t.Fatalf("invalid config accepted: %+v", config)
		}
	}
}

// TestPublicResponsesExcludeAnswers 检查 JSON 契约不泄漏验证所需的答案、目标区域和正确横坐标。
func TestPublicResponsesExcludeAnswers(t *testing.T) {
	client, _ := newTestClient(t, Config{})
	text, err := client.GenerateText(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	slide, err := client.GenerateSlide(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	click, err := client.GenerateClick(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, challenge := range []any{text, slide, click} {
		data, err := json.Marshal(challenge)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]any
		if err := json.Unmarshal(data, &fields); err != nil {
			t.Fatal(err)
		}
		for _, private := range []string{"answer", "Answer", "position", "Position", "targets", "Targets", "x", "secretKey"} {
			if _, ok := fields[private]; ok {
				t.Fatalf("leaked field: %s", private)
			}
		}
	}
}

// TestMemoryStoreContract 验证零值、存储副本、过期、取消及后台清理无需协程的约定。
func TestMemoryStoreContract(t *testing.T) {
	var store MemoryStore
	input := []byte("original")
	if err := store.Set(t.Context(), "copy", input, time.Minute); err != nil {
		t.Fatal(err)
	}
	input[0] = 'X'
	value, err := store.Take(t.Context(), "copy")
	if err != nil || string(value) != "original" {
		t.Fatal("Set retained caller buffer")
	}
	value, err = store.Take(t.Context(), "copy")
	if err != nil || value != nil {
		t.Fatal("Take did not consume")
	}
	if err := store.Set(t.Context(), "expired", []byte("x"), time.Millisecond); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	value, err = store.Take(t.Context(), "expired")
	if err != nil || value != nil {
		t.Fatal("expired value returned")
	}
	if err := store.Set(t.Context(), "bad-ttl", input, 0); err == nil {
		t.Fatal("invalid TTL accepted")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := store.Set(ctx, "cancelled", input, time.Minute); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := store.Take(ctx, "cancelled"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	store.mu.Lock()
	store.items["stale"] = memoryItem{value: []byte("x"), expiresAt: time.Now().Add(-time.Minute)}
	store.nextCleanup = time.Now().Add(-time.Minute)
	store.mu.Unlock()
	if err := store.Set(t.Context(), "trigger", input, time.Minute); err != nil {
		t.Fatal(err)
	}
	store.mu.Lock()
	_, remains := store.items["stale"]
	store.mu.Unlock()
	if remains {
		t.Fatal("inactive expired key retained after cleanup")
	}
}

// TestExpiredChallenges 所有类型通过同一存储过期，不会仅依赖前端倒计时。
func TestExpiredChallenges(t *testing.T) {
	client, store := newTestClient(t, Config{TTL: time.Millisecond})
	challenge, err := client.GenerateText(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	answer := store.challenge(t, client, "text", challenge.ID).Answer
	time.Sleep(5 * time.Millisecond)
	if ok, err := client.VerifyText(t.Context(), challenge.ID, answer); ok || err != nil {
		t.Fatal("expired challenge accepted")
	}
}

// BenchmarkGenerateText 提供可在目标机器重复运行的题图生成性能基线。
func BenchmarkGenerateText(b *testing.B) {
	client, err := New(Config{})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := client.GenerateText(b.Context()); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkGenerateSlide 测量滑块题图与 PNG 编码成本。
func BenchmarkGenerateSlide(b *testing.B) {
	client, err := New(Config{})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := client.GenerateSlide(b.Context()); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkGenerateClick 测量中文绘制、旋转与 PNG 编码成本。
func BenchmarkGenerateClick(b *testing.B) {
	client, err := New(Config{})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := client.GenerateClick(b.Context()); err != nil {
			b.Fatal(err)
		}
	}
}
