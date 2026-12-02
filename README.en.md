# LifeVault

[简体中文](README.md) · English

LifeVault is a self-hosted personal journal for photos, videos and notes. Group events into plans, upload media to your own private Tencent Cloud COS bucket, and revisit each event from a browser or Android phone.

You can manage plans and events, edit event notes, track uploads, browse media and recover deleted items. The [feature guide](docs/features.en.md) describes what each client and the server support.

| Directory | Purpose |
| --- | --- |
| `lifevault-web/` | Vue 3 and TypeScript web client |
| `lifevault-app/` | Kotlin and Jetpack Compose Android client with a persistent Room upload queue |
| `lifevault-service/` | Go API, account management CLI and media worker |

## Run locally

### 1. Start the server

Install Go 1.22.4 or a compatible newer version, MySQL 8 and Redis. Create a database and grant the application account permission to create tables and read and write records. Provision a private Tencent Cloud COS bucket.

```sh
cd lifevault-service
cp configs/.env.example configs/.env
```

On Windows PowerShell, use `Copy-Item` to copy example files. In `configs/.env`, set the database connection, Redis address, COS region, bucket, app ID and server-side credentials. Generate an independent random JWT secret of at least 32 bytes for `AUTH_JWT_SECRET`.

Set the owner password at the prompt, then start the API. Its default local HTTP address is `http://127.0.0.1:10005`.

```sh
go run ./cmd/lifevault-account -conf ./configs -env local set-password -username owner
go run ./cmd/lifevault-service -conf ./configs -env local
```

In another terminal, start the worker from `lifevault-service/`. Install FFmpeg, ffprobe, libvips and libheif for preview and cover generation. The service Dockerfile lists its native dependencies.

```sh
go run ./cmd/lifevault-media-worker -conf ./configs -env local
```

### 2. Open the web client

From the repository root, run the following commands with Node.js 22.22.2 or a later 22.x release.

```sh
cd lifevault-web
npm ci
npm run dev
```

Open the address printed by Vite and sign in with the owner account. The dev server proxies `/v1` to the local API. To use a different API, set `VITE_DEV_API_PROXY` as shown in `.env.example`.

Configure bucket CORS for the actual web origin. Allow the headers and methods required by the upload SDK, including GET, HEAD, PUT and multipart operations. The worker generates previews after the server confirms each upload.

### 3. Build the Android client

Install JDK 17 and Android SDK Platform 35. Open `lifevault-app/` in Android Studio. Copy `deployment.example.properties` to `deployment.local.properties`. Set `apiBaseUrl` to an HTTPS API address your phone can reach, ending in a slash.

```sh
cd lifevault-app
./gradlew :app:assembleDebug
```

On Windows, run `gradlew.bat :app:assembleDebug`. The debug APK is written to `app/build/outputs/apk/debug/` and supports Android 8.0 and later.

## Development and license

Run `go test ./...` in the service directory, `npm test` and `npm run build` in the web directory, and `./gradlew :app:testDebugUnitTest` in the Android directory. See the [contribution guide (Chinese)](CONTRIBUTING.md) for submission details. Original project code is available under the [MIT License](LICENSE). Third-party components retain their own licenses and notices.
