# 参与开发

报告问题时请注明客户端、版本、复现步骤、实际结果和预期结果。上传故障可以用合成图片复现。请先移除日志中的 Cookie、签名下载地址、账户名和对象路径。

从独立分支提交修改，并在对应模块目录运行检查。

| 模块 | 命令 |
| --- | --- |
| Go | `go test ./...` |
| Web | `npm ci`、`npm test`、`npm run build` |
| Android | 配置 README 所述的本地 HTTPS 地址后，运行 `./gradlew :app:testDebugUnitTest :app:assembleDebug` |

修改 API 时，请同步更新 proto 和生成文件，并检查 Web 与 Android 客户端的调用。Go 服务的 Makefile 提供 `make init`、`make api`、`make config` 和 `make wire`。

在 Pull Request 中说明修改影响哪个使用场景、验证了哪些平台，以及是否需要调整数据库或部署配置。截图请使用虚构的账户和媒体。
