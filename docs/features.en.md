# LifeVault features

[Project home](../README.en.md) · [简体中文](features.zh-CN.md)

| Task | What you can do | Where |
| --- | --- | --- |
| Organize a journal | Group events into plans. Write notes and attach photos and videos to an event. | Plans and events on Web and Android |
| Browse media | Open an event to browse its media and view photo and video previews. | Event details on both clients |
| Upload files | Select media and track uploads. Android persists tasks locally and supports background uploads. The API supports multipart uploads. | Web upload list and Android upload screen |
| Recover deleted items | Browse the trash, restore events or media, or permanently delete them. | Trash on both clients |
| Manage an account | Sign in, sign out and change your password. The server includes a command for setting an account password. | Client account settings and server CLI |
| Process media | Generate previews, thumbnails and video covers asynchronously, with retries for failed jobs. | Media worker |
| Control access | Upload directly to a private COS bucket using temporary credentials. Retrieve media through expiring signed URLs. | API and Tencent Cloud COS |

Uploads and access to original files require a configured COS bucket. Preview generation also requires a running worker and its media tools. A preview may still be processing after an upload finishes.
