# goconv

语言： [English](./README.md) | **简体中文**

[![Go Version](https://img.shields.io/badge/Go-1.26+-00ADD8?logo=go)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](./LICENSE)
[![Repository](https://img.shields.io/badge/GitHub-goconv%2Fgoconv-181717?logo=github)](https://github.com/goconv/goconv)

`goconv` 是一个面向后端服务、AI 工作流和自动化系统的无头文档转换服务。它把 **LibreOffice、Pandoc、Poppler、Ghostscript** 封装成统一的 HTTP API，结果直接落盘并返回可下载 URL，不再在响应里塞进超大的 base64 文件内容。

仓库地址：<https://github.com/goconv/goconv>

---

完整文档见 [`docs/`](./docs/README.md)：

- [API 参考](./docs/API.md)
- [配置参考](./docs/CONFIGURATION.md)
- [部署指南](./docs/DEPLOYMENT.md)
- [Go SDK 指南](./docs/SDK.md)
- [架构说明](./docs/ARCHITECTURE.md)

## 目录

- [特性](#特性)
- [架构](#架构)
- [快速开始](#快速开始)
- [API 一览](#api-一览)
- [输出模型](#输出模型)
- [请求选项](#请求选项)
- [PDF 工具](#pdf-工具)
- [Artifact 下载](#artifact-下载)
- [健康检查与可观测性](#健康检查与可观测性)
- [鉴权与 CORS](#鉴权与-cors)
- [配置参考](#配置参考)
- [Docker 部署](#docker-部署)
- [Go SDK](#go-sdk)
- [项目结构](#项目结构)
- [开发与测试](#开发与测试)
- [故障排查](#故障排查)
- [贡献](#贡献)
- [License](#license)

---

## 特性

- **一个 API 覆盖多种格式**：文档、表格、演示、绘图、PDF，以及常见图片链路。
- **为服务端场景设计**：无头执行、隔离临时 profile、并发/队列/超时全可配。
- **不再 base64**：`POST /v1/convert` 等端点把产物写入 `storage.output_dir`，直接在响应里返回可下载的 HTTP 链接（`url` 字段）。
- **磁盘暂存上传**：上传解析直接走 multipart + 磁盘缓冲，避免 `io.ReadAll` 造成的 OOM。
- **生产就绪**：配置校验、优雅关停、Prometheus 指标、后台清理、X-Internal-Token 鉴权（常量时间比较）、可配置 CORS。
- **Go SDK 开箱即用**：`pkg/goconv` 支持重试、超时、可选本地 soffice 回退。

## 架构

```
┌──────────────┐   multipart    ┌───────────────────────────┐   exec    ┌─────────────────────┐
│  Client /SDK │ ─────────────► │  goconv (Go + Gin)        │ ────────► │  soffice / pandoc   │
│              │ ◄──────────── │                           │ ◄──────── │  pdftoppm / gs ...  │
└──────────────┘   JSON (url)   │  ┌─────────────────────┐  │           └─────────────────────┘
                                │  │ middleware          │  │
                                │  │  CORS / Auth /      │  │
                                │  │  Metrics / Logging  │  │
                                │  ├─────────────────────┤  │
                                │  │ handler + router    │  │
                                │  ├─────────────────────┤  │
                                │  │ service             │  │
                                │  │  converter / pdf /  │  │
                                │  │  pandoc / thumb /   │  │
                                │  │  retention janitor  │  │
                                │  └─────────────────────┘  │
                                │          ▲                │
                                │          │   write        │
                                │  ┌───────┴─────────────┐  │
                                │  │ storage/outputs/    │  │
                                │  │   <job>/            │  │
                                │  │     main.pdf        │  │
                                │  │     asset-01.png …  │  │
                                │  └─────────────────────┘  │
                                └───────────────────────────┘
```

工作流程：

1. 客户端以 `multipart/form-data` 上传；Gin + Go 直接把文件写入临时目录，避免整块读到内存。
2. service 层根据源 / 目标格式选择合适的引擎（LibreOffice、Pandoc、Poppler、Ghostscript 或内置的 tabular JSON 解析器）。
3. 每个请求生成一个 `jobDir`（`storage/outputs/<uuid>/`），所有主产物和附属 assets 写入该目录。
4. API 响应返回一个 `url` 字段（以及可选的 `assets[].url` 列表），客户端可直接 `GET` 下载。
5. 后台的 `RetentionJanitor` 定期清理过期的 jobDir。

## 快速开始

> **推荐使用 Docker 运行。** 应用依赖 LibreOffice、Pandoc、Poppler、Ghostscript 以及 CJK 字体，容器镜像 `goconv-tools` 已经把这些依赖和字体一次性装好，版本可控、不污染宿主机，生产和开发体验一致。只有在需要快速迭代 Go 代码时才推荐第二种宿主机模式。

### 方式一：Docker Compose（推荐）

```bash
git clone https://github.com/goconv/goconv.git
cd goconv

export GOCONV_TOKEN=change-me          # 可选：启用鉴权
make up                                # 构建 goconv-tools + goconv 镜像，并 docker compose up -d
```

`make up` 等价于：

```bash
make docker-local                      # 构建 goconv-tools:latest 和 goconv:latest
docker compose up -d
```

compose 会：

- 暴露 `8000` 端口（可用 `GOCONV_PORT` 覆盖）。
- 挂载 `./storage` 为持久化目录（输出与日志）。
- 挂载 `./config` 只读，默认使用 `config/prod.yml`。
- 自带 `wget http://127.0.0.1:8000/v1/healthz` 健康检查与资源限制。

常用命令：

```bash
make logs           # 跟随日志
make down           # 停止并清理
docker compose ps   # 查看状态
```

### 方式二：直接跑容器

```bash
make docker-local
docker run --rm -d --name goconv \
  -p 8000:8000 \
  -e GOCONV_TOKEN=change-me \
  -v $(pwd)/storage:/app/storage \
  goconv:latest
```

### 方式三：宿主机跑 Go 二进制 + 容器化工具（开发用）

改 Go 代码时用这个，编辑–运行循环最快。**宿主机只需要 Docker**；
LibreOffice、Pandoc、Poppler、Ghostscript 全部从 `goconv-tools` 镜像里调。

```bash
make docker-tools           # 构建 goconv-tools:latest（首次 / 升级工具链时）
make build                  # 编译 ./bin/server
./bin/server -conf config/local.yml
```

`config/local.yml` 已经设了 `runtime.mode: docker`，每次调用工具都会走
`docker run goconv-tools`，你不用、也不应该在宿主机上装任何转换工具。

> **"在宿主机安装 LibreOffice / Pandoc 等依赖" 的方式已经不再支持。** 手工
> 装出来的工具链和 CI、生产环境版本容易漂移；请用上面 `goconv-tools` 镜像。

### 冒烟测试

```bash
curl http://127.0.0.1:8000/v1/healthz
curl http://127.0.0.1:8000/v1/readyz
curl http://127.0.0.1:8000/v1/formats | jq .
```

### 第一次转换

```bash
curl -X POST http://127.0.0.1:8000/v1/convert \
  -F "file=@document.docx" \
  -F "target_format=pdf" | jq .
```

响应示例：

```json
{
  "format": "pdf",
  "url": "http://127.0.0.1:8000/v1/outputs/2c7e…/document.pdf",
  "content_type": "application/pdf",
  "meta": {
    "source_format": "docx",
    "quality": "lossless",
    "duration_ms": 1382
  }
}
```

> `url` 是一个可直接 `GET` 下载的 HTTP 链接，由同一个 goconv 服务托管（路由为 `/v1/outputs/:job/:file`）。若服务部署在反向代理之后，建议在配置中设置 `http.public_url`（例如 `https://goconv.example.com`），网关会据此生成外网可访问的绝对链接；未配置时默认使用请求的 `Host`（并识别 `X-Forwarded-Proto` / `X-Forwarded-Host`）。

## API 一览

所有业务接口都挂载在 `/v1` 下，默认需要 `X-Internal-Token`；`/v1/healthz`、`/v1/readyz`、`/v1/metrics` 始终豁免鉴权。

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/v1/healthz` | 存活探针（不依赖外部二进制） |
| `GET` | `/v1/readyz` | 检查 soffice / pandoc / pdftoppm / pdftohtml / gs |
| `GET` | `/v1/formats` | 当前支持的源→目标格式矩阵 |
| `GET` | `/v1/metrics` | Prometheus 指标 |
| `POST` | `/v1/convert` | 通用文档转换 |
| `POST` | `/v1/thumbnail` | 首页缩略图 |
| `POST` | `/v1/pdf/pages` | PDF 指定页渲染为图片 |
| `POST` | `/v1/pdf/split` | 按页范围拆分 PDF |
| `POST` | `/v1/pdf/merge` | 合并多个 PDF |
| `POST` | `/v1/pdf/compress` | 压缩 PDF |

> 业务端点的响应里直接携带产物的 `url`（以及可能的 `assets[].url`），客户端 `GET` 这些链接即可下载，无需再单独记忆其他路由。

Swagger UI（默认本地配置）：

- <http://127.0.0.1:8000/swagger/index.html>

### 支持的转换一览

`GET /v1/formats` 现在会返回两层信息：

1. `categories[]`：粗粒度分类，以及该分类的能力并集
2. `formats[]`：精确到单个 source format 的 source -> target 映射

如果你要做前端展示、表单校验或动态下拉联动，请直接使用 `formats[]`。
下面这张表是对同一份数据的便于阅读的汇总。

| 源格式 | 精确目标格式 | 说明 |
| --- | --- | --- |
| 大多数 Writer 输入：`doc`, `docx`, `odt`, `rtf`, `txt`, `html`, `xhtml`, `epub` | `doc`, `docx`, `odt`, `rtf`, `txt`, `html`, `xhtml`, `md`, `pdf`, `epub`, `png`, `jpg`, `xls`, `xlsx`, `xlsm`, `ods`, `csv`, `tsv`, `ppt`, `pptx`, `odp` | 对每个具体源格式来说，需要把“自己转自己”去掉，因为同格式请求会被拒绝。 |
| Markdown 特例：`md` | `docx`, `odt`, `rtf`, `txt`, `html`, `pdf`, `epub` | Markdown 走的是 Pandoc 特殊链路，不支持 `md -> doc`、`md -> xhtml`、`md -> png`，也不支持 `md -> xlsx` 这类 Office bridge。 |
| 大多数表格输入：`xls`, `xlsx`, `xlsm`, `ods`, `csv`, `tsv` | `xls`, `xlsx`, `xlsm`, `ods`, `csv`, `tsv`, `json`, `html`, `pdf`, `png`, `jpg`, `doc`, `docx`, `odt`, `rtf`, `txt`, `xhtml`, `md`, `epub`, `ppt`, `pptx`, `odp` | 包含 `xlsx -> docx`、`csv -> pptx` 这类跨 Office 类别转换；同格式请求会被拒绝。 |
| JSON 表格输入：`json` | `xls`, `xlsx`, `xlsm`, `ods`, `csv`, `tsv`, `html`, `pdf`, `png`, `jpg` | JSON 不桥接到 Writer / Impress 输出。 |
| 幻灯片：`ppt`, `pptx`, `odp` | `ppt`, `pptx`, `odp`, `html`, `pdf`, `png`, `jpg`, `svg`, `doc`, `docx`, `odt`, `rtf`, `txt`, `xhtml`, `md`, `epub`, `xls`, `xlsx`, `xlsm`, `ods`, `csv`, `tsv` | 包含 `pptx -> pdf`、`pptx -> svg`、`pptx -> xlsx`；同格式请求会被拒绝。 |
| 绘图 / 图片：`odg`, `svg`, `png`, `jpg`, `jpeg` | `odg`, `svg`, `pdf`, `png`, `jpg`, `html` | Draw 类，仅支持绘图 / 图片 / PDF / HTML 方向；同格式请求会被拒绝，`jpeg` 作为输入会被规范化为 `jpg`。 |
| PDF：`pdf` | `png`, `jpg`, `html` | `/v1/convert` 中的 PDF 输入只支持导出；若要分页渲染、拆分、合并、压缩，请用 `/v1/pdf/pages`、`/v1/pdf/split`、`/v1/pdf/merge`、`/v1/pdf/compress`。 |

几个实用判断规则：

- **不要把 `categories[].sources x categories[].targets` 当成严格的笛卡尔积。** 真正精确的判断请看 `formats[]`。
- **Writer / Calc / Impress 三大类之间多数 Office 输入可以互转**，内部会通过 HTML bridge 串起来，所以 `docx -> xlsx`、`xlsx -> docx`、`pptx -> csv` 都是支持的。
- **`html` / `xhtml` 作为输入时按目标格式归类**：`html -> docx` 走 Writer，`html -> xlsx` 走 Calc，`html -> pptx` 走 Impress。
- **`jpeg` 会在内部规范化为 `jpg`**。

## 输出模型

`POST /v1/convert` 等端点不再返回 base64 内联内容，也不直接返回服务器本地路径，而是：

1. 为每个请求生成一个 job 目录 `storage/outputs/<uuid>/`。
2. 主产物写入该目录，并以 `url` 字段返回 `/v1/outputs/<job>/<file>` 的 HTTP 下载链接。
3. 附属 assets（例如 HTML 导出时的图片、拆分 PDF 的分页）写入同一目录，通过 `assets[].url` 暴露下载链接。
4. 过期产物由 `RetentionJanitor` 周期性清理。

返回体示例：

```json
{
  "format": "html",
  "url": "http://127.0.0.1:8000/v1/outputs/8f1c…/report.html",
  "content_type": "text/html; charset=utf-8",
  "assets": [
    { "name": "report_assets/image1.png",
      "content_type": "image/png",
      "url": "http://127.0.0.1:8000/v1/outputs/8f1c…/report_assets%2Fimage1.png" }
  ],
  "meta": { "source_format": "docx", "duration_ms": 2012 }
}
```

所有链接都映射到 `storage.output_dir` 根目录下的实际文件；下载端点会做路径穿越检查。生成的 URL 遵循 `http.public_url` 配置；未配置时默认拼接请求来源的 scheme/host（支持 `X-Forwarded-Proto`、`X-Forwarded-Host` 反向代理头）。

## 请求选项

`POST /v1/convert` 支持的 multipart 字段：

| 字段 | 必填 | 说明 |
| --- | --- | --- |
| `file` | 是 | 源文件 |
| `target_format` | 是 | 目标扩展名，如 `pdf`, `docx`, `png` |
| `source_format` | 否 | 手动覆盖源格式 |
| `bundle_assets` | 否 | HTML/XHTML 等支持 assets 的链路是否返回附件列表（默认 `true`） |
| `csv_options` | 否 | CSV/TSV 的 JSON 选项 |
| `pdf_options` | 否 | PDF 渲染/导出的 JSON 选项 |
| `image_options` | 否 | 图片渲染的 JSON 选项 |
| `sheet` | 否 | 表格的工作表选择器 JSON |

所有 JSON 选项都会严格解析（包括未知字段检查）。非法布尔值、页码范围、CSV
分隔符/引号和图片模式会返回 `INVALID_REQUEST`。图片目标可通过
`image_options.width` / `height` 按原始宽高比限制输出尺寸。

常见示例：

```bash
# png -> pdf
curl -X POST http://127.0.0.1:8000/v1/convert \
  -F "file=@cover.png" \
  -F "target_format=pdf"

# xlsx -> csv，按 sheet 拆分
curl -X POST http://127.0.0.1:8000/v1/convert \
  -F "file=@book.xlsx" \
  -F "target_format=csv" \
  -F 'csv_options={"split_sheets":true}'

# xlsx -> json / json -> xlsx
curl -X POST http://127.0.0.1:8000/v1/convert -F "file=@book.xlsx" -F "target_format=json"
curl -X POST http://127.0.0.1:8000/v1/convert -F "file=@book.json" -F "target_format=xlsx"
```

错误返回体统一为：

```json
{ "code": "CONVERT_FAILED", "message": "...", "stderr": "..." }
```

`code` 对应 `api/v1` 的错误常量（`INVALID_REQUEST` / `FILE_TOO_LARGE` / `UNSUPPORTED_FORMAT` / `CONVERT_FAILED` / `TIMEOUT` / `QUEUE_FULL` / `INTERNAL`），HTTP 状态码按 code 映射。

## PDF 工具

```bash
# 渲染第 1、3 页为 PNG
curl -X POST http://127.0.0.1:8000/v1/pdf/pages \
  -F "file=@sample.pdf" -F "pages=1,3" -F "format=png"

# 按页拆分
curl -X POST http://127.0.0.1:8000/v1/pdf/split \
  -F "file=@sample.pdf" -F "ranges=1-3,5-7"

# 合并多个 PDF
curl -X POST http://127.0.0.1:8000/v1/pdf/merge \
  -F "files=@a.pdf" -F "files=@b.pdf"

# 压缩 PDF
curl -X POST http://127.0.0.1:8000/v1/pdf/compress \
  -F "file=@sample.pdf" -F "quality=ebook"
```

- `/v1/pdf/pages` 与 `/v1/pdf/split` 返回 `assets: [...]`，并在顶层提供首个产物的 `url`。
- `/v1/pdf/merge` 与 `/v1/pdf/compress` 返回单个产物对象（包含 `url`）。

所有产物都落在 `storage.output_dir` 下，响应里的 `url` 字段是可以直接 `GET` 的 HTTP 链接。

## Artifact 下载

客户端只需对业务响应里的 `url`（或 `assets[].url`）发起 `GET` 即可：

```bash
curl -OJ "http://127.0.0.1:8000/v1/outputs/2c7e…/document.pdf"
```

- 链接的生命周期与 `storage.retention.ttl` 一致，到期后 `RetentionJanitor` 会清理掉 job 目录。
- URL 路径严格限定在 `storage.output_dir` 内部，非法跨目录请求会被拒绝。
- 响应会携带 `Content-Disposition: attachment`。
- 设置了 `auth.token` 时，下载同样需要带上 `X-Internal-Token`。部署在反向代理之后建议配置 `http.public_url`，这样响应里的 `url` 会是对外可访问的绝对地址。

## 健康检查与可观测性

| 端点 | 说明 |
| --- | --- |
| `GET /v1/healthz` | 仅返回 `ok`，不依赖外部二进制 |
| `GET /v1/readyz` | 依次探测 `soffice / pandoc / pdftoppm / pdftohtml / gs`；任一不可用返回 `503` |
| `GET /v1/metrics` | 输出 Prometheus 文本格式指标 |

核心指标（命名空间 `goconv_http_*`）：

| 指标 | 类型 | 标签 |
| --- | --- | --- |
| `goconv_http_requests_total` | Counter | `method`, `route`, `status` |
| `goconv_http_request_duration_seconds` | Histogram | `method`, `route` |
| `goconv_http_request_size_bytes` | Histogram | `method`, `route` |

默认还会附带 Go 进程基础指标（`go_*`, `process_*`）。

日志中间件：

- 请求/响应体各自最多采样 4 KiB（超出追加 `...[truncated]`）。
- 仅当 `Content-Type` 为 `text/*`、`application/json`、`application/xml`、`application/x-www-form-urlencoded` 时才打印 body；二进制响应不会被写入日志。
- `/v1/convert`, `/v1/thumbnail`, `/v1/pdf/*` 默认加入白名单，不打印 body（文件上传/下载）。

## 鉴权与 CORS

**Token 鉴权**：

- 设置 `auth.token`（或 `GOCONV_TOKEN` 环境变量）后，所有业务请求必须带 `X-Internal-Token`。
- 比较使用 `subtle.ConstantTimeCompare`，避免时序侧信道。
- `/v1/healthz`、`/v1/readyz`、`/v1/metrics`、`/healthz`、`/readyz` 始终豁免 token。

**CORS** 通过 `cors.*` 配置：

```yaml
cors:
  allowed_origins: ["https://web.example.com"]
  allow_credentials: false
  allowed_methods: ["GET", "POST", "OPTIONS"]
  allowed_headers: ["Content-Type", "X-Internal-Token", "Authorization"]
```

- `allowed_origins: ["*"]` 时自动禁用 credentials（浏览器规范要求）。
- 未匹配的 Origin 不会回写 `Access-Control-Allow-Origin`，浏览器侧会拒绝。
- 未设置 `allowed_methods` / `allowed_headers` 时，会回显 preflight 请求里原始的 `Access-Control-Request-*` 头。

## 配置参考

`config/local.yml` / `config/prod.yml`：

```yaml
http:
  host: 127.0.0.1
  port: 8000
  shutdown_timeout: 15s        # 优雅关停超时

cors:
  allowed_origins: ["*"]
  allow_credentials: false
  allowed_methods: []
  allowed_headers: []

runtime:
  mode: local                  # local | docker
  docker:
    bin: "docker"
    image: "goconv-tools:latest"
    extra_args: []

libreoffice:
  bin: ""                      # 空则走容器内的默认路径 / docker 模式下的镜像内名称
  max_concurrency: 4
  queue_mode: wait             # wait | reject
  queue_timeout: 30s
  exec_timeout: 120s
  tmp_dir: "./tmp"

pandoc:
  bin: ""
  exec_timeout: 60s

pdftools:
  pdftoppm_bin: ""
  pdftohtml_bin: ""
  ghostscript_bin: ""
  default_image_dpi: 150

limits:
  max_file_size: 104857600     # 100 MiB

features:
  enable_markdown: true
  enable_pdf_raster: true
  enable_pdf_manipulate: true
  enable_thumbnail: true

auth:
  token: ${GOCONV_TOKEN}

storage:
  output_dir: "./storage/outputs"
  retention:
    ttl: 24h                   # <= 0 关闭清理
    sweep_interval: 15m

log:
  log_level: debug
  mode: both                   # file | console | both
  encoding: console            # json | console
  log_file_name: "./storage/logs/server.log"
  max_backups: 30
  max_age: 7
  max_size: 1024
  compress: true
```

启动时会做基础校验：

- `http.host` 非空；`http.port ∈ [1, 65535]`。
- `runtime.mode ∈ {"", local, docker}`；docker 模式要求 `runtime.docker.image` 与 `runtime.docker.bin`。
- `limits.max_file_size > 0`。
- `env=prod` 且 `auth.token` 为空时仅告警。

校验失败会以非零码退出并在日志里输出所有错误信息。

### 运行时模式

- `runtime.mode=local`：goconv 直接调用宿主机上的 `soffice`、`pandoc`、`pdftoppm` 等二进制。
- `runtime.mode=docker`：goconv 本身仍在宿主机运行，但每次调用工具时通过 `docker run` 启动 `runtime.docker.image` 容器。此模式下 `libreoffice.tmp_dir` 需可写并会被挂载到容器。

### 资源控制

- `libreoffice.max_concurrency`：同一时间可执行的 soffice 任务数。
- `libreoffice.queue_mode`：`wait`（默认，超过并发上限排队）或 `reject`（直接返回 `503 QUEUE_FULL`）。
- `libreoffice.queue_timeout`：等待进入并发槽位的最大时长。
- `libreoffice.exec_timeout` / `pandoc.exec_timeout`：单次执行超时。

### 保留策略

`storage.retention` 控制后台 `RetentionJanitor`：

- `ttl`：job 目录 mtime 超过该值则删除；`0` 使用默认 24h，负值禁用。
- `sweep_interval`：扫描频率，默认 15 分钟。

启动后首个 tick 会立即执行一次清理，再按 `sweep_interval` 循环。

## Docker 部署

Docker 是**推荐的部署方式**。镜像拆成两层：

1. **`goconv-tools`**：LibreOffice、Pandoc、Poppler、Ghostscript、CJK 字体——重而稳定。
2. **`goconv`**：应用镜像，`FROM goconv-tools`——只打进去自己的二进制和配置，小且构建快。

### 使用 docker-compose（推荐）

仓库自带 `docker-compose.yml`：

```bash
make up         # = make docker-local + docker compose up -d
make logs       # tail 日志
make down       # 停止并清理
```

支持的环境变量：

- `GOCONV_TOKEN`：启用内部鉴权，所有业务请求需带 `X-Internal-Token`。
- `GOCONV_PORT`：宿主机端口，默认 `8000`。
- `TZ`：容器时区，默认 `Asia/Shanghai`。

### 纯 docker run

```bash
make docker-local     # 构建 goconv-tools + goconv
docker run --rm -d --name goconv \
  -p 8000:8000 \
  -e GOCONV_TOKEN=change-me \
  -v $(pwd)/storage:/app/storage \
  goconv:latest
```

开启鉴权后客户端需带 `-H "X-Internal-Token: change-me"`。

### 两种运行语义

"goconv 进程跑在哪" 与 "怎么调工具" 是两件事。**官方只支持以下两种组合**：

| 场景 | goconv 进程 | `runtime.mode` | 说明 |
| --- | --- | --- | --- |
| **生产推荐** | `goconv:latest` 容器内 | `local` | 工具已经装在镜像里，直接 exec |
| **开发** | 宿主机 `./bin/server` | `docker` | Go 代码在宿主机改；每次调工具走 `docker run goconv-tools` |

没有"在宿主机安装 LibreOffice / Pandoc" 的第三种路径。
`config/prod.yml` 用 `runtime.mode: local`（容器内部工具现成）；
`config/local.yml` 用 `runtime.mode: docker`（宿主机只装 Docker，工具走镜像）。

## Go SDK

仓库自带 Go 客户端：`pkg/goconv`。

```go
client := goconv.New(
    "http://127.0.0.1:8000",
    goconv.WithToken("secret"),
    goconv.WithTimeout(90*time.Second),
    goconv.WithRetries(2),
    goconv.WithRetryBackoff(300*time.Millisecond),
    goconv.WithLocalFallback(true), // 可选：服务不可达时降级到本地 soffice
)

file := goconv.File("report.docx", docxBytes)
result, err := client.Convert(ctx, goconv.NewConvertRequest(file, "pdf"))
if err != nil {
    panic(err)
}
fmt.Println(result.URL) // /v1/outputs/<job>/<file> 的下载链接
body, _ := client.DownloadResult(ctx, result)
_ = body
```

客户端接口：

| 方法 | 说明 |
| --- | --- |
| `Convert(ctx, ConvertRequest) (*ConvertResult, error)` | 通用转换 |
| `Thumbnail(ctx, ThumbnailRequest) (*ConvertResult, error)` | 缩略图 |
| `PDFPages(ctx, PDFPagesRequest) ([]Asset, error)` | PDF 页渲染 |
| `PDFSplit(ctx, PDFSplitRequest) ([]Asset, error)` | PDF 拆分 |
| `PDFMerge(ctx, PDFMergeRequest) (*Asset, error)` | PDF 合并 |
| `PDFCompress(ctx, PDFCompressRequest) (*Asset, error)` | PDF 压缩 |
| `Formats(ctx) (*FormatsInfo, error)` | 支持矩阵 |
| `HealthCheck(ctx) error` | 调用 `/v1/healthz` |

更顺手的 helper：

- `New(...)` 返回具体类型 `*goconv.HTTPClient`。
- `File(...)` / `FileFromPath(...)` 用来构造可复用的 `NamedFile` 输入。
- `NewConvertRequest(...)`、`NewThumbnailRequest(...)`、`NewPDFPagesRequest(...)`、`NewPDFMergeRequest(...)`、`NewPDFCompressRequest(...)` 提供更紧凑的 builder 风格请求构造。
- `Download(...)`、`DownloadResult(...)`、`DownloadAsset(...)` 会自动复用 SDK 上的 token 和 HTTP client 下载产物。
- `FormatsInfo.TargetsFor(source)` 和 `FormatsInfo.Supports(source, target)` 方便在 SDK 侧做动态校验。

选项：

| Option | 说明 |
| --- | --- |
| `WithToken(string)` | 设置 `X-Internal-Token` |
| `WithHTTPClient(*http.Client)` | 自定义 HTTP 客户端 |
| `WithTimeout(time.Duration)` | 覆盖默认超时（默认 150s） |
| `WithRetries(int)` | 瞬态网络错误重试次数（默认 1） |
| `WithRetryBackoff(time.Duration)` | 两次重试间的退避（默认 200ms） |
| `WithLocalFallback(bool)` | 服务不可达时降级到本地 soffice |

重试逻辑只覆盖幂等读 / 空闲失败（连接重置、`context deadline exceeded` 等），每次重试都会重建 multipart body，避免 `bytes.Buffer` 被消费后再发送空请求。

## 项目结构

```text
cmd/server/                 入口 + 配置校验 + wire
internal/
  handler/                  HTTP 处理器（convert / thumbnail / pdf / outputs / health / formats）
  router/                   路由装配
  server/                   Gin server 组装
  service/                  转换引擎与编排
  middleware/               CORS / Auth / Logging / Metrics
api/v1/                     对外数据结构（请求、响应、错误码）
pkg/
  app/                      进程生命周期
  config/                   viper 封装
  goconv/                   Go SDK
  log/                      zap 封装
  server/http/              HTTP server wrapper
config/                     local.yml / prod.yml
docs/                       swag 生成的 swagger.json/yaml
testdata/                   测试素材（开放数据 / 小文件）
storage/                    运行期输出与日志（git 忽略）
```

## 开发与测试

常用 Make 目标：

| 目标 | 说明 |
| --- | --- |
| `make init` | 安装 wire / swag / staticcheck |
| `make build` | 构建 `./bin/server` |
| `make run` | 直接 `go run ./cmd/server` |
| `make test` | `go test -race -cover ./...` |
| `make lint` | `go vet` + `staticcheck` |
| `make fmt` | `gofmt -s -w .` |
| `make tidy` | `go mod tidy` |
| `make swag` | 重新生成 Swagger |
| `make docker` / `make docker-tools` / `make docker-local` | 构建镜像 |
| `make docker-run` | 运行容器 |
| `make clean` | 清理 `bin/`、覆盖率文件、`storage/outputs/*` |

端到端测试不强制依赖本机二进制：涉及外部工具的用例会以 mock runner 或 fake binary 运行；可通过 `-skip` 手动跳过。

## 故障排查

| 症状 | 检查项 |
| --- | --- |
| `/v1/readyz` 返回 `503` | 容器部署（`runtime.mode=local`）：`goconv:latest` 镜像过期，重建 `goconv-tools`；宿主机开发（`runtime.mode=docker`）：确认 `docker run goconv-tools:latest soffice --version` 能执行 |
| 某次转换一直卡住 | 源文件大小、各引擎的 `exec_timeout`、是否有遗留的 `soffice.bin` 进程 |
| 报 `CONVERT_FAILED` 并提到 profile/temp | `libreoffice.tmp_dir` 是否可写 |
| 中/日/韩乱码 | 安装 Noto CJK 或对应字体 |
| `413 FILE_TOO_LARGE` | 调大 `limits.max_file_size` |
| `503 QUEUE_FULL` | 加大 `libreoffice.max_concurrency` 或把 `queue_mode` 调回 `wait` |
| CORS 被浏览器拦 | 检查 `cors.allowed_origins` 是否显式包含前端域名 |
| 下载端点 `404` | 确认 `path` 来自同一个 goconv 实例、没被 retention 清掉 |

## 贡献

欢迎 issue 与 PR：

- 新增转换链路请同步更新 `GET /v1/formats`、单元测试、README 示例。
- 改动外部 API（请求体、响应结构、路径、鉴权）请同步 `docs/swagger.json` 与 SDK。
- 提交前执行 `make fmt && make lint && make test`。

## License

MIT. 见 [LICENSE](./LICENSE)。
