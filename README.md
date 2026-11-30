# mago — 磁力解析下载客户端

一个用 Go 编写的极简磁力下载客户端：TOML 配置驱动、纯 Go 无 CGO、支持多任务并发与断点续传，仅提供命令行界面。

## 特性

- **纯 Go / 无 CGO**：状态库使用 `modernc.org/sqlite`，piece 完成度使用 BoltDB 后端，可在 `CGO_ENABLED=0` 下构建。
- **配置驱动**：所有用户可调参数来自 `runtimes/config/config.toml`；拼写错误的配置项会直接报错，不会静默使用零值。
- **多任务并发**：一个 BT 客户端可同时管理多个 torrent，各任务独立获取元数据并下载。
- **断点续传**：已完成 piece 由 BoltDB 持久化记录；状态库记录任务状态与进度，中断后重新读取磁力即可跳过已完成 piece。
- **种子文件导出**：元数据获取成功后自动生成 `.torrent`（类似迅雷），保存在独立目录；可通过配置关闭。
- **磁力历史记录**：记录所有添加过的磁力、添加/完成时间与重复添加次数，`history` 可查看完整磁力链接。
- **下载控制**：下载限速（KB/s）、上传开关、每个 torrent 的最大连接 peer 数、元数据等待超时。
- **极简 CLI**：`add` / `list` / `history` / `resume` / `pause`，infohash 支持唯一前缀匹配。

## 目录结构

```
mago/
├── cmd/magdown/          # 程序入口与 CLI 命令分发
│   ├── main.go           # 极简入口，仅调用 run
│   ├── app.go            # 启动初始化、命令分发、下载会话
│   ├── commands.go       # add/list/history/resume/pause 实现
│   └── usage.go          # 帮助文本
├── internal/
│   ├── config/           # TOML 配置加载、校验、默认模板生成
│   ├── downloader/       # BT 客户端组装、磁力下载、进度上报
│   ├── format/           # CLI 输出格式化辅助
│   └── store/            # SQLite 任务状态持久化
├── docs/
│   └── TODO.md           # 原始功能规划
├── scripts/
│   ├── dev.sh            # 构建、调试、检查、打包、清理
│   └── download.sh       # 下载任务管理统一入口
├── runtimes/             # 所有运行时产物（已在 .gitignore 中忽略）
│   ├── bin/              # 可执行文件
│   ├── config/           # config.toml
│   ├── downloads/        # 下载的文件
│   ├── state/            # state.db（任务状态数据库）
│   ├── completion/       # .torrent.bolt.db（piece 完成度记录）
│   └── torrents/         # 自动导出的 .torrent 种子文件
├── config.toml.example   # 默认配置模板
├── .gitignore
├── go.mod / go.sum
└── README.md
```

可执行文件放在 `runtimes/bin/` 时，配置与数据文件会自动落到 `runtimes/` 下对应的子目录；若把可执行文件复制到其他位置独立部署，配置文件会生成在可执行文件同级，数据仍按配置中的相对路径生成在该目录同级。

## 环境要求

- Go 1.27 或更高版本（`go.mod` 为 `go 1.27.0`）。
- 无需 CGO，无需外部数据库或系统依赖。

主要依赖（均为当前稳定版）：

| 依赖 | 用途 |
|------|------|
| `github.com/anacrolix/torrent v1.64.0` | BT 协议核心 |
| `github.com/BurntSushi/toml v1.6.0` | TOML 配置解析 |
| `modernc.org/sqlite v1.63.0` | 纯 Go SQLite 状态库 |
| `golang.org/x/time v0.16.0` | 下载限速器 |
| `go.etcd.io/bbolt`（间接） | piece 完成度持久化 |

## 快速开始

1. 构建到运行时目录（在 `mago/` 目录下执行）：

   ```bash
   # Windows
   go build -trimpath -ldflags="-s -w" -o runtimes/bin/magdown.exe ./cmd/magdown

   # Linux / macOS
   go build -trimpath -ldflags="-s -w" -o runtimes/bin/magdown ./cmd/magdown
   ```

2. 首次运行会在 `runtimes/config/` 下生成 `config.toml`，程序会提示修改后重新运行：

   ```text
   已生成 .../runtimes/config/config.toml，请按需修改后重新运行。
   ```

3. 按需编辑 `runtimes/config/config.toml`（可参考 `config.toml.example`），然后添加任务：

   ```bash
   runtimes/bin/magdown add "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567&dn=example"
   ```

4. 查看任务与进度：

   ```bash
   runtimes/bin/magdown list
   ```

## 脚本

项目提供两个 Bash 脚本，在 `mago/` 目录下执行即可（Windows 下用 Git Bash）：

- `scripts/dev.sh`：通用构建、调试、检查与打包。
  - `./scripts/dev.sh build`：构建发布版到 `runtimes/bin/magdown[.exe]`。
  - `./scripts/dev.sh debug`：构建带调试符号的版本，便于排查。
  - `./scripts/dev.sh check`：格式检查、测试、静态检查、构建一次完成。
  - `./scripts/dev.sh package [version]`：打包二进制、`README.md` 和配置模板到 `dist/`；可用 `GOOS` / `GOARCH` 指定目标平台。
  - 还支持 `test`、`vet`、`fmt`、`fmt-check`、`tidy`、`clean`、`help`。
- `scripts/download.sh`：下载功能统一入口。
  - `./scripts/download.sh add "magnet:..."`：添加磁力并下载。
  - `./scripts/download.sh list` / `history [infohash]`：查看任务或历史详情。
  - `./scripts/download.sh resume <infohash>` / `pause <infohash>`：恢复或暂停任务。
  - `./scripts/download.sh start`（或 `all`）：续传所有 `downloading` 任务。
  - `./scripts/download.sh config`：显示当前使用的配置文件路径。

两个脚本都支持 `help` 子命令。下载脚本默认调用 `runtimes/bin/magdown[.exe]`，也可通过 `MAGDOWN_BIN` 环境变量指定其他二进制。

## 命令

| 命令 | 说明 |
|------|------|
| `magdown` | 启动并续传所有 `downloading` 状态的任务；Ctrl+C 退出 |
| `magdown add <magnet>` | 添加磁力任务并立即开始下载 |
| `magdown list` | 列出所有任务、状态、进度与最近一次速度 |
| `magdown history` | 列出全部磁力历史记录，最近添加的在前 |
| `magdown history <infohash>` | 查看单条历史详情，含完整磁力链接、添加/完成时间与添加次数 |
| `magdown resume <infohash>` | 把暂停/中断的任务恢复为 `downloading` 并立即下载 |
| `magdown pause <infohash>` | 把任务标记为 `paused`，下次启动下载时不会恢复 |
| `magdown help` | 显示帮助 |

`<infohash>` 可以只输入唯一前缀，例如 `0123456789ab`；若前缀匹配多个任务会提示写得更完整。

## 磁力历史记录

状态库会保留所有添加过的磁力链接（当前没有删除任务命令），`history` 提供完整历史视角：

- `history` 按添加时间倒序列出记录，含状态、进度、添加时间、完成时间和累计添加次数。
- `history <infohash>` 显示单条详情，包括**完整磁力链接**，方便复制给其他客户端；infohash 支持唯一前缀。
- 完成时间只在首次完成时写入，再次下载完成后不会覆盖。

**重复添加同一磁力时的行为**：当前是自动覆盖，不会弹出选择。`add` 会更新记录、把状态改为 `downloading`、进度字段归零，并立即开启一次下载会话；由于已完成 piece 记录在 `runtimes/completion/`，本地文件不会被整体重新下载，只是重新获取元数据并校验。程序会打印提示说明该磁力已存在。保留首次添加时间，并累加添加次数；如果只想恢复任务，请用 `resume`。

## 多任务并发

支持。一次下载会话由一个 `torrent.Client` 管理多个 torrent，每个任务独立等待元数据、独立下载，进度循环逐个上报。需要注意：

- CLI 是前台单会话：`add` 和 `resume` 会把**所有** `downloading` 状态的任务一起加载，而不只是刚指定的那一个。
- `pause` 只修改数据库状态，对已在运行的会话不会热生效；要停止当前会话请按 Ctrl+C，之后被暂停的任务不会再被加载。
- 每个 torrent 的连接数受 `network.max_peers` 限制。

## 种子文件（.torrent）导出

magnet 链接只包含 infohash，不含种子文件。程序通过 DHT / tracker 取回元数据（info dictionary）后，会按标准格式封装并保存到 `runtimes/torrents/<infohash>.torrent`——和迅雷的做法一致。导出发生在元数据就绪时，写入采用临时文件 + 原子重命名，已存在的同名文件不会被覆盖。

用途：把任务交给其他 BT 客户端、长期做种、断网后无需重新检索元数据即可恢复任务。如果不需要，可在配置中设置 `save_torrent = false`；该开关只影响导出，不影响下载和断点续传。

注意：冷门资源如果一直取不到元数据，就不会生成种子文件（此时也无法开始下载）。

## 配置项

配置文件 `runtimes/config/config.toml`；其中的相对路径均相对于 `runtimes/` 目录（而非当前工作目录）。

| 配置键 | 默认值 | 落点 | 说明 |
|--------|--------|------|------|
| `download.dir` | `./downloads` | `runtimes/downloads/` | 下载文件保存目录 |
| `download.rate_limit_kb` | `0` | — | 下载限速（KB/s），`0` 表示不限速；burst 固定为 1 MB |
| `network.listen_port` | `42069` | — | BT 监听端口，`0` 表示随机端口 |
| `network.enable_upload` | `true` | — | 是否允许上传；关闭后可能影响获取 peer |
| `network.max_peers` | `50` | — | 每个 torrent 的最大已连接 peer 数 |
| `network.magnet_timeout_sec` | `120` | — | 等待磁力元数据的最长秒数，超时后本次跳过该任务 |
| `storage.state_db` | `./state/state.db` | `runtimes/state/state.db` | 任务状态 SQLite 数据库 |
| `storage.completion_dir` | `./completion` | `runtimes/completion/` | piece 完成度目录（内含 `.torrent.bolt.db`） |
| `storage.save_torrent` | `true` | — | 元数据就绪后是否导出 `.torrent`；旧配置缺少此键时按开启处理 |
| `storage.torrent_dir` | `./torrents` | `runtimes/torrents/` | 种子文件保存目录 |

**修改配置后必须重启程序**。限速通过 `rate.Limiter` 在构建 BT 客户端时设置，无法在运行中动态调整。

## 断点续传原理

1. `add` 时把 `infohash`、原始磁力链接和状态写入 `runtimes/state/state.db`。
2. 下载过程中，`anacrolix/torrent` 把每个已完成 piece 写入 `runtimes/completion/.torrent.bolt.db`。
3. Ctrl+C 或正常退出时，客户端与完成度存储被关闭，缓冲区中的 piece 状态被刷写。
4. 下次启动（无参数运行、`add` 或 `resume`）时，程序从状态库取出 `downloading` 任务并重新 `AddMagnet`；由于完成度数据库已记录 piece 状态，已完成的 piece 会被自动跳过。

因此，**请不要删除 `runtimes/completion/` 下的 BoltDB 文件**，否则会重新校验/下载已完成 piece。`runtimes/` 整体已在 `.gitignore` 中忽略，不会被提交到版本库。

## 说明与限制

- 默认构建约 30 MB，其中约 11 MB 是调试符号与符号表，约 15 MB 是 Go 运行时与类型元数据，第三方库合计约 5 MB（SQLite 约 2 MB、BT 核心约 1 MB）。建议按上方命令加 `-trimpath -ldflags="-s -w"` 构建，可降到约 20 MB，功能不受影响。
- 不做 GUI / Web 界面，不做种子制作与做种管理面板，不支持运行中动态改配置。
- 磁力链接必须是包含 v1 infohash（`urn:btih:`）的有效 magnet URI。
- 下载速度显示由每秒统计的 UsefulData 字节增量计算得出；首次采样为 `0 B/s`。
- 单个文件列表最多打印 20 项，更多文件会在日志中提示省略数量。
- 任务超时或添加失败时，状态仍保留为 `downloading`，错误信息写入 `list` 输出；下一次启动会重试。

## 开发

```bash
./scripts/dev.sh check                           # 格式、测试、vet、构建一次完成
./scripts/dev.sh test                            # 仅运行单元测试
./scripts/dev.sh vet                             # 仅静态检查
./scripts/dev.sh build                           # 编译（剥离符号，体积约减 32%）
```

也可以直接调用等价的 Go 命令：

```bash
CGO_ENABLED=0 go test ./...
CGO_ENABLED=0 go vet ./...
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o runtimes/bin/magdown.exe ./cmd/magdown
```

原始设计与验收标准见 [docs/TODO.md](docs/TODO.md)。
