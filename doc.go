// Package captcha 提供字母数字、滑块拼图和文字点选验证码。
//
// 使用 New(Config{}) 创建默认内存客户端，或通过 Config.Store 注入外部存储。
// 每个挑战仅允许验证一次，答案正确、错误及过期均不能重放。
// 图片可使用LoadImage或LoadImageFS/LoadImagesFS从本地路径或embed.FS加载，无需手动解码。
// Verify 方法应在服务端受保护的业务入口调用，不能信任客户端声明的验证结果。
package captcha
