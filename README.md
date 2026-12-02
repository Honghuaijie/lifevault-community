# LifeVault

简体中文 · [English](README.en.md)

LifeVault 是一个可以自行部署的个人生活记录应用。你可以按计划和事件整理照片、视频和文字笔记，通过浏览器或 Android 客户端查看记录。媒体原件保存在自己的腾讯云 COS 私有桶中。

**主要功能**包括计划与事件管理、事件笔记、照片和视频上传、媒体预览、上传任务和回收站。查看[完整功能清单](docs/features.zh-CN.md)，了解各端支持范围和部署条件。

| 目录 | 用途 |
| --- | --- |
| `lifevault-web/` | Vue 3 与 TypeScript 编写的 Web 客户端，支持事件浏览、笔记编辑和媒体上传 |
| `lifevault-app/` | Kotlin 与 Jetpack Compose 编写的 Android 客户端，使用 Room 保存上传任务 |
| `lifevault-service/` | Go API、账户管理命令和独立的媒体处理 Worker |

## 本地运行

### 1. 配置后端

准备 Go 1.22.4 或与项目兼容的更高版本、MySQL 8、Redis，以及一个腾讯云 COS 私有桶。在 MySQL 中创建空数据库，并为应用账户授予该库的建表和读写权限。

```sh
cd lifevault-service
cp configs/.env.example configs/.env
```

在 `configs/.env` 中填写数据库连接、Redis 地址、COS 区域、桶名、APP ID 和服务端密钥。生成独立的随机值作为 `AUTH_JWT_SECRET`（至少 32 字节）。Windows PowerShell 可用 `Copy-Item` 复制示例文件。

在同一目录运行以下命令，按提示设置本地账户密码，然后启动 API。默认 HTTP 地址为 `http://127.0.0.1:10005`。

```sh
go run ./cmd/lifevault-account -conf ./configs -env local set-password -username owner
go run ./cmd/lifevault-service -conf ./configs -env local
```

在另一个终端进入 `lifevault-service` 并运行媒体 Worker。预览图和视频封面依赖 FFmpeg、ffprobe、libvips 和 libheif，安装方式可参考该目录的 Dockerfile。

```sh
go run ./cmd/lifevault-media-worker -conf ./configs -env local
```

### 2. 打开 Web 客户端

从仓库根目录运行以下命令。建议使用 Node.js 22.22.2 或更新的 22.x 版本。

```sh
cd lifevault-web
npm ci
npm run dev
```

打开终端显示的本地地址，用刚创建的账户登录。Vite 默认将 `/v1` 请求转发到本地 API。需要连接其他实例时，可按 `.env.example` 设置 `VITE_DEV_API_PROXY`。

浏览器使用短期凭证直传 COS。请在桶的 CORS 设置中允许实际 Web 来源、上传所需请求头，以及 GET、HEAD、PUT 和分片上传所需的方法。上传确认后由 Worker 生成预览。

### 3. 构建 Android 客户端

准备 JDK 17 和 Android SDK Platform 35，在 Android Studio 中打开 `lifevault-app`。将该目录的 `deployment.example.properties` 复制为 `deployment.local.properties`，把 `apiBaseUrl` 改为手机可访问、以斜杠结尾的 HTTPS API 地址。示例域名仅用于展示格式。

```sh
cd lifevault-app
./gradlew :app:assembleDebug
```

Windows 使用 `gradlew.bat :app:assembleDebug`。调试包位于 `app/build/outputs/apk/debug/`，支持 Android 8.0 及以上版本。

## 开发与授权

测试命令和提交方式见 [贡献指南](CONTRIBUTING.md)。本项目的原创代码采用 [MIT 许可证](LICENSE)。第三方组件遵循各自的许可证和源码声明。
