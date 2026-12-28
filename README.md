# navi

navi 是一个可离线使用的内网导航站。Go 进程同时提供 React 页面、JSON API 和 SQLite 存储，最终构建为单个可执行文件；页面不加载 CDN、网络字体或其他外部前端资源。

## 快速开始

要求：Go 1.27、Node.js 22+、npm。

```sh
make build
./bin/navi-$(go env GOOS)-$(go env GOARCH)
```

Windows 当前平台产物为 `bin/navi-windows-amd64.exe`。启动后访问 `http://127.0.0.1:8080`。首次启动会创建管理员账号 `admin`，并在控制台日志中打印一次随机生成的初始密码（也可通过 `NAVI_ADMIN_PASSWORD` 预先指定）；登录后请在“设置 → 账号”中修改密码。

仅供局域网访问时：

```sh
navi --remote --port 8080
```

不加 `--remote` 时只监听 `127.0.0.1`。数据目录默认为可执行文件同级的 `data/`（`data/navi.db`，上传文件在 `data/files/`），与启动时的工作目录无关；需要改变位置时用 `--data-dir` 或 `NAVI_DATA_DIR` 指定。首次初始化会添加百度、微软Bing Search、Google Search 三张私有样例卡片，不访问互联网，也不会重复插入。

## Docker

镜像是多阶段构建：Node 22 打包前端单文件 → Go 静态编译（`CGO_ENABLED=0`）→ Alpine 运行阶段，使用固定 uid/gid `10001` 的非 root 用户，数据目录为 `/data`。

```sh
docker build -t navi:latest .
docker run -d --name navi -p 8080:8080 -v navi-data:/data navi:latest
```

或使用仓库自带的 Compose 文件：

```sh
docker compose up -d
docker compose logs -f
```

Compose 用命名卷 `navi-data` 保存数据库与上传文件，容器内可直接写入。若要把数据放到宿主机指定目录，改为绑定挂载并先执行 `mkdir -p ./data && sudo chown 10001:10001 ./data`。

网络无法直连 `proxy.golang.org` 时，用构建参数覆盖 Go 模块代理：

```sh
docker build -t navi:latest --build-arg GOPROXY=https://goproxy.cn,direct .
```

容器内默认监听所有网卡（`NAVI_REMOTE=true`），否则宿主端口映射无法访问；容器内可用的环境变量与下方[配置](#配置)一致。

## 功能

- 多用户、管理员用户管理、argon2id 密码、7 天自动续期会话；右上角账号菜单可直达用户、网站和备份管理。
- 两级分组、组成员只读共享、共享卡片单张或批量添加到自己的分组（含未分组）、卡片收藏与收藏筛选、隐藏共享分组。
- 私有 / 分组可见 / 公开三种范围，公开页无需登录。
- 详细 / 简洁 / 列表三种卡片视图，搜索、可见范围、收藏与失效筛选。
- 卡片和分组拖拽排序、跨组移动、键盘拖拽、批量选择与操作、右键菜单。
- 后台抓取标题和图标、标题首字、域名首字母、64 个离线 SVG 内置图标、自定义上传和图标地址。
- 点击统计、常用板块、手动失效检测；卡片支持单张“测试连接”并显示延迟毫秒数（≤100ms 绿色、≤300ms 橙色、>300ms 红色），分组标题栏支持一键探测整组，多选后可批量探测。
- 回收站 30 天保留与恢复、删除撤销、删除确认弹窗开关（默认开启）。
- 浏览器书签 HTML / JSON 导入导出、整站 ZIP 备份与恢复；个人 JSON 不包含自定义图标文件，整站备份才包含图标与背景图。
- 深浅色与跟随系统、12 套高饱和强调色、自定义背景、8–24px 全局圆角实时预览（初始化默认 20px）；网站名称、说明、欢迎文字、Logo 和 SVG favicon 均可配置，浏览器标签默认显示“Navi - 离线优先的团队导航”。
- 拖入网址快速添加，以及“添加到 navi”书签代码。

## 开发

```sh
make deps       # 安装依赖
make dev        # Go :8080 + Vite :5173
make test         # Go 与 Vitest
make test-go-race # Go 竞态检测（工具链不可用时自动跳过）
make lint       # go vet、gofmt、TypeScript
make build      # 只构建当前 GOOS/GOARCH
make build-all  # linux/arm64、linux/amd64、windows/amd64
```

前端使用 Vite 单文件插件生成 `web/dist/index.html`，复制到 `internal/web/dist/` 并生成 gzip，再由 `go:embed` 内嵌。单独编译 Go 且尚未构建前端时，程序显示构建提示页。

持续集成由 `.github/workflows/build.yml` 提供：手动触发时用 `target` 参数选择 `all` / `linux/arm64` / `linux/amd64` / `windows/amd64`，推送到 `main` 或 `v*` 标签时自动构建全部平台，打 `v*` 标签时额外发布 GitHub Release。持续集成不构建容器镜像，镜像仅用于本地部署。详见 [`docs/design/04-构建与交付.md`](docs/design/04-构建与交付.md)。

备用用户命令：

```sh
navi user add <用户名>
navi user passwd <用户名>
navi version
```

`user` 子命令与主程序使用同一默认数据目录；若启动时用了 `--data-dir`，这里也要带上同样的参数。

## 配置

| 命令行 | 环境变量 | 默认值 | 用途 |
| --- | --- | --- | --- |
| `--remote` | `NAVI_REMOTE` | `false` | 监听所有网卡 |
| `--port` | `NAVI_PORT` | `8080` | HTTP 端口 |
| `--data-dir` | `NAVI_DATA_DIR` | 可执行文件同级的 `data/` | 数据目录 |
| — | `NAVI_SESSION_HOURS` | `168` | 会话小时数 |
| — | `NAVI_ICON_FETCH` | `true` | 自动抓取标题与图标 |
| — | `NAVI_ADMIN_PASSWORD` | 空（首次启动随机生成并打印到日志） | 仅首次初始化管理员；显式指定时至少 8 位 |
| — | `NAVI_LOG_LEVEL` | `info` | 日志级别，取值 `debug` / `info` / `warn` / `error`，非法值会在启动时报错 |

## 数据安全

- 仅允许 HTTP/HTTPS 卡片网址；SVG 上传会删除脚本、事件和外部引用，并只通过图片响应提供。
- 会话 Cookie 使用 `HttpOnly`、`SameSite=Lax`，数据库只保存令牌 SHA-256。
- 写接口校验同源 `Origin`；同一来源 IP + 用户名连续 5 次登录失败锁定 5 分钟。
- 整站恢复仅管理员可操作，必须再次输入密码；恢复前的数据目录会保留为带时间戳的副本（自动保留最近 3 份），恢复期间后台抓取与失效检测任务会先停止，完成后再继续。
- 自动抓取和失效检测是仅有的外部网络请求来源；内网用途下允许访问内网地址，但自动抓取仅允许 80/443 端口。

详细产品和接口约定见 [`docs/design`](docs/design)。
