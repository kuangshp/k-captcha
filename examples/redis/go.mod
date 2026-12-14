module github.com/kuangshp/k-captcha/examples/redis

go 1.26.0

require (
	github.com/kuangshp/k-captcha v0.3.0
	github.com/redis/go-redis/v9 v9.24.1
)

require (
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	go.uber.org/atomic v1.12.0 // indirect
	golang.org/x/image v0.49.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/text v0.45.0 // indirect
)

replace github.com/kuangshp/k-captcha => ../..
