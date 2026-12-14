package redisstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	captcha "github.com/kuangshp/k-captcha"
	"github.com/redis/go-redis/v9"
)

// TestRedisStoreContract 通过真实 Redis 验证跨客户端、过期、并发单次消费及错误答案消费。
func TestRedisStoreContract(t *testing.T) {
	addr := os.Getenv("CAPTCHA_TEST_REDIS")
	if addr == "" {
		t.Skip("set CAPTCHA_TEST_REDIS to a dedicated test Redis")
	}
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() { rdb.Close() })
	if err := rdb.Ping(t.Context()).Err(); err != nil {
		t.Fatal(err)
	}
	store := RedisStore{Client: rdb}
	prefix := fmt.Sprintf("k-captcha-test:%d", time.Now().UnixNano())
	key := prefix + ":single"
	if err := store.Set(t.Context(), key, []byte("value"), time.Minute); err != nil {
		t.Fatal(err)
	}
	var accepted atomic.Int32
	var group sync.WaitGroup
	for range 32 {
		group.Add(1)
		go func() {
			defer group.Done()
			data, err := store.Take(t.Context(), key)
			if err != nil {
				t.Error(err)
			}
			if string(data) == "value" {
				accepted.Add(1)
			}
		}()
	}
	group.Wait()
	if accepted.Load() != 1 {
		t.Fatalf("GETDEL accepted %d times", accepted.Load())
	}
	if err := store.Set(t.Context(), key, []byte("expired"), 5*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	time.Sleep(15 * time.Millisecond)
	if data, err := store.Take(t.Context(), key); data != nil || err != nil {
		t.Fatalf("expired data: %s %v", data, err)
	}
	creator, err := captcha.New(captcha.Config{Store: store, Prefix: prefix})
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := captcha.New(captcha.Config{Store: store, Prefix: prefix})
	if err != nil {
		t.Fatal(err)
	}
	challenge, err := creator.GenerateText(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	key = prefix + ":text:" + challenge.ID
	t.Cleanup(func() { rdb.Del(context.Background(), key) })
	// 仅测试从服务端存储读取正确答案；生产代码不能将其返回客户端。
	raw, err := rdb.Get(t.Context(), key).Bytes()
	if err != nil {
		t.Fatal(err)
	}
	var stored struct{ Answer string }
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	if ok, err := verifier.VerifyText(t.Context(), challenge.ID, stored.Answer); !ok || err != nil {
		t.Fatalf("shared verification: %v %v", ok, err)
	}
	if ok, err := creator.VerifyText(t.Context(), challenge.ID, stored.Answer); ok || err != nil {
		t.Fatal("replay accepted")
	}
	challenge, err = creator.GenerateText(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	key = prefix + ":text:" + challenge.ID
	if ok, err := verifier.VerifyText(t.Context(), challenge.ID, "wrong!"); ok || err != nil {
		t.Fatal("wrong answer accepted")
	}
	if _, err := rdb.Get(t.Context(), key).Result(); !errors.Is(err, redis.Nil) {
		t.Fatalf("wrong answer not consumed: %v", err)
	}
	if ok, err := verifier.VerifyText(t.Context(), strings.Repeat("a", 64), "wrong"); ok || err != nil {
		t.Fatal("missing ID accepted")
	}
}

// ExampleRedisStore 演示将已有连接注入库，不触发网络请求。
func ExampleRedisStore() {
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:6379"})
	defer rdb.Close()
	client, err := captcha.New(captcha.Config{Store: RedisStore{Client: rdb}})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(client != nil)
	// Output: true
}
