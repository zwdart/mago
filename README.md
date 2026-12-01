# mago — 磁力下载客户端

本地优先的磁力下载客户端：同一份代码同时提供 **命令行** 与 **MyGo 原生桌面界面**。使用 Go 编写，无 WebView、无账号、无云端，配置和下载数据都保存在本机。

本项目融合了原 `zrss` 的桌面应用能力，但已完整剔除 RSS / 订阅 / 文章阅读 / OPML 相关功能；保留下来的通用能力（原生多栏 UI、搜索、主题、托盘、通知、后台任务、设置、导入导出、更新检查等）都已映射到磁力下载场景。

## 特性

- **双入口**：`mago` 默认启动桌面界面，也支持全部 CLI 子命令；`magdown` 保留纯命令行兼容入口。
- **多任务并发**：一个 BT 客户端同时管理多个 torrent，各任务独立获取元数据与下载。
- **断点续传**：已完成 piece 由 BoltDB 持久化，状态库保存任务进度与历史。
- **种子文件导出**：元数据就绪后自动生成 `.torrent`（类似迅雷），可关闭。
- **按文件选择下载**：桌面端获取元数据后，无论单文件还是多文件都会弹出文件选择框（类似迅雷），默认全部选中；可勾选目录/文件、全选 / 全不选 / 反选，确认后才开始下载。选择会持久化，CLI 仍默认下载全部文件。长文件名采用**保留扩展名的中间省略**（`开头…结尾.mkv`），并有独立的「类型 / 大小」列，后缀始终可见；鼠标悬停显示完整相对路径。
- **剪贴板提示**：默认只在窗口首次打开 / 从托盘恢复 / 重新获得焦点时读取一次剪贴板并弹框询问，不常驻读取。需要「复制即弹」可在设置里打开**后台持续监听**（默认关闭，隐藏到托盘后每秒读一次）。弹框显示任务名称与链接，可选「忽略 / 关闭提示 / 开始下载」；应用已在前台时可用菜单或托盘的**从剪贴板添加**直接添加。支持从整段文字或多个链接中识别，同一内容不会重复打扰，应用内「复制磁力」不会误触发。
- **磁力历史**：记录完整磁力、添加/完成时间与重复添加次数。
- **原生界面**：三种布局（默认「左侧 + 中间」，可切换「仅中间」「三栏」），浅色 / 深色 / 跟随系统，五种强调色。
- **国际化**：内置简体中文与 English，设置中切换即时生效；新增语言只需添加一个 JSON 文件，无需改代码。
- **搜索**：按名称、磁力、infohash、文件列表即时搜索，保留最近 8 条搜索词。
- **系统集成**：托盘、后台下载、完成/失败通知、关闭窗口留在托盘。
- **数据维护**：SQLite 状态库整理、磁力列表导入导出、搜索历史清理。
- **应用内更新**：基于 MyGo Updater，使用 Ed25519 签名校验更新包。
- **纯 Go / 无 CGO**：状态库使用 `modernc.org/sqlite`，piece 完成度使用 BoltDB。

## 目录结构

```
mago/
├── main.go               # MyGo 桌面打包入口
├── cmd/
│   ├── mago/             # 统一入口：默认 UI，子命令走 CLI
│   └── magdown/          # 纯 CLI 兼容入口
├── internal/
│   ├── cli/              # CLI 命令实现
│   ├── config/           # TOML 配置加载、校验、默认模板
│   ├── downloader/       # BT 客户端、下载与进度上报
│   ├── format/           # 输出格式化
│   ├── i18n/             # 国际化：翻译、语言检测、运行时切换
│   │   └── locales/      # zh-CN.json / en-US.json（新增语言放这里）
│   ├── store/            # SQLite 任务、设置、搜索历史
│   └── uiapp/            # MyGo 原生桌面界面
├── docs/TODO.md          # 原始功能规划
├── scripts/
│   ├── dev.sh            # 构建、测试、打包、MyGo 运行
│   ├── download.sh       # 下载任务 CLI 快捷入口
│   ├── keygen.sh         # 更新签名密钥
│   ├── build.sh          # 带签名更新清单的 MyGo 构建
│   └── release.sh        # 发版辅助
├── resources/icon.png    # 应用图标
├── mygo.json             # MyGo 应用标识与更新配置
├── .github/workflows/    # CI 与标签发布流程
├── build/                # MyGo 打包产物（已忽略）
├── runtimes/             # 所有运行时产物（已忽略）
│   ├── bin/              # mago[.exe] / magdown[.exe]
│   ├── config/           # config.toml
│   ├── downloads/        # 下载文件
│   ├── state/            # state.db
│   ├── completion/       # .torrent.bolt.db
│   └── torrents/         # 导出的 .torrent
├── config.toml.example
├── CHANGELOG.md          # 发版说明（同时写进更新清单）
├── .gitattributes        # 发布脚本保持 LF
├── .gitignore
├── go.mod / go.sum
└── README.md
```

## 环境要求

- Go 1.27 或更高版本（`go.mod` 为 `go 1.27.0`）。
- 无需 CGO，无需外部数据库。
- 桌面界面由 MyGo 原生绘制，Linux 需要 GTK 3；不依赖 WebView。

## 快速开始

```bash
cd mago
./scripts/dev.sh build
```

配置文件是可选的：首次运行不写任何文件，直接用内置默认值启动，因此装在只读目录（如 `/opt`）里也能正常使用。需要自定义时执行 `mago config init` 生成模板（路径见「配置项」一节），改完重启生效。

**启动界面：**

```bash
runtimes/bin/mago          # 或 mago ui
```

**使用命令行：**

```bash
runtimes/bin/mago add "magnet:?xt=urn:btih:...&dn=example"
runtimes/bin/mago list
runtimes/bin/mago history
runtimes/bin/mago start    # 命令行续传全部 downloading 任务
```

`magdown` 是纯 CLI 兼容入口；无参数时直接启动命令行下载会话。

## CLI 命令

| 命令 | 说明 |
|------|------|
| `mago` / `mago ui` | 启动桌面界面 |
| `mago start` | 命令行续传所有 `downloading` 任务 |
| `mago add <magnet>` | 添加磁力并立即下载 |
| `mago list` | 列出任务、状态、进度与速度 |
| `mago history` | 按添加时间倒序列出磁力历史 |
| `mago history <infohash>` | 查看单条详情，含完整磁力链接 |
| `mago resume <infohash>` | 恢复暂停/中断的任务 |
| `mago pause <infohash>` | 暂停任务 |
| `mago help` | 显示帮助 |

`<infohash>` 支持唯一前缀。

## 桌面界面

- **侧栏**：全部任务、下载中、已完成、已暂停、今天添加；底部有添加、导入、导出、设置。
- **任务列表**：显示状态、进度条、速度、infohash 前缀与添加时间；选中项用淡色背景加左侧细条标识；右键可暂停/恢复、复制磁力、打开目录、移除记录。
- **详情区**：显示进度、速度、活跃 peer、添加/完成时间、添加次数、完整磁力与文件列表。所有文本都可拖选后右键复制，或按 `Cmd/Ctrl+C` 复制。
- **添加任务**：`Cmd/Ctrl+N` 或侧栏 `+`，粘贴 magnet 后回车。获取元数据后**无论单文件还是多文件**都会弹出文件选择窗口，默认全部选中：目录节点可整目录勾选，支持全选 / 全不选 / 反选，显示每个文件大小与已选总大小；确认后才开始下载。取消新增会清理该任务记录。已开始的任务可在详情区点“选择文件”重新调整。CLI 无界面，添加后仍直接下载全部文件。
- **剪贴板速添**：默认在窗口打开或切回前台时检查一次剪贴板，发现磁力链接就弹框询问；点「开始下载」走上面的文件选择流程，「忽略」只跳过本次，「关闭提示」会关掉整个功能。窗口已经在前台时，用 `Cmd/Ctrl+Shift+M` 或托盘菜单的「从剪贴板添加」直接添加。想要复制后立即弹出（含托盘隐藏状态），在设置中打开「后台持续监听」。
- **布局**：设置 → 外观 → 界面布局，或「显示」菜单 → 界面布局，可选 **左侧 + 中间**（默认，侧栏 + 任务列表，列表占满剩余宽度）、**仅中间**（只有任务列表，顶部提供搜索、视图切换、添加、设置）、**三栏**（侧栏 + 列表 + 详情）。前两种布局下点列表右上角的「显示详情」可临时打开右侧详情栏，点详情里的关闭按钮收起；窗口尺寸由 MyGo 记忆。

### 快捷键

| 快捷键 | 操作 |
|--------|------|
| `Cmd/Ctrl + N` | 添加磁力 |
| `Cmd/Ctrl + Shift + M` | 从剪贴板添加（手动） |
| `Cmd/Ctrl + R` | 启动全部任务 |
| `Cmd/Ctrl + F` | 聚焦搜索 |
| `Cmd/Ctrl + O` | 打开下载目录 |
| `Cmd/Ctrl + ,` | 打开设置 |
| `Cmd/Ctrl + 1` … `4` | 全部 / 下载中 / 已完成 / 已暂停 |
| `J` / `K` 或 `↓` / `↑` | 上/下一个任务 |
| `Space` | 暂停或恢复当前任务 |
| `Delete` | 移除当前任务记录（保留文件） |
| `Esc` | 清除搜索 |
| `Cmd/Ctrl + =` / `-` | 调整详情字号 |

### 设置

- **语言**：简体中文 / English，切换后立即生效并保存到状态库；命令行也会沿用该选择。
- **外观**：跟随系统 / 浅色 / 深色，五种强调色，详情字号，界面布局（默认「左侧 + 中间」）。
- **下载**：剪贴板提示（默认开启，仅窗口回到前台时检查一次）、后台持续监听（默认关闭）、自动重试超时任务（关闭 / 15 分钟 / 30 分钟 / 1 小时 / 2 小时 / 6 小时）、完成通知、失败通知、启动全部任务。
- **托盘**：显示托盘图标、关闭窗口时留在托盘。
- **数据**：数据库路径与大小、`VACUUM` 整理、磁力列表导入/导出、清空搜索历史。
- **更新**：自动检查、自动下载安装、立即检查；不支持自替换的安装方式会打开发布页。
- **关于**：版本信息。

## 磁力历史与重复添加

`history` 保留所有添加过的磁力；重复 `add` 同一磁力时不会询问用户，而是：

- 更新记录、状态改为 `downloading`、进度字段归零；
- 保留首次添加时间与首次完成时间，累加添加次数；
- 已完成 piece 记录在 `runtimes/completion/`，不会整体重新下载，只会重新获取元数据并校验；
- 打印明确提示；若只想恢复任务，使用 `resume` 或界面中的“恢复下载”。

## 多任务并发

支持。一次会话由一个 `torrent.Client` 管理多个 torrent，各自独立获取元数据与下载，进度逐秒上报。注意：

- CLI 的 `add` / `resume` / `start` 会把所有 `downloading` 任务一起加载。
- `pause` 只改数据库状态；CLI 会话中需按 Ctrl+C 退出后重新启动，界面中暂停会立即从当前会话移除任务。
- 每个 torrent 的 peer 数受 `network.max_peers` 限制。

## 种子文件（.torrent）导出

magnet 链接只含 infohash。程序通过 DHT / tracker 取回元数据后，按标准格式写入 `runtimes/torrents/<infohash>.torrent`。写入采用临时文件 + 原子重命名，已存在的非空文件不覆盖。冷门资源若取不到元数据，则不会生成种子文件。设置 `save_torrent = false` 可关闭导出，不影响下载和断点续传。

## 配置项

配置文件**可选**：没有文件时直接用内置默认值，不会向安装目录写任何东西。需要自定义时用 `mago config init` 生成模板，`mago config` 查看实际路径。

| 场景 | 配置文件 | 数据目录（下载 / 状态库 / 完成度 / 种子） |
|------|----------|------------------------------------------|
| 系统安装（deb / dmg / installer） | Linux `~/.config/mago/config.toml`；macOS `~/Library/Application Support/mago/config.toml`；Windows `%AppData%\mago\config.toml` | Linux `~/.local/share/mago/`；macOS `~/Library/Application Support/mago/`；Windows `%LOCALAPPDATA%\mago\` |
| 源码 / 便携（存在 `runtimes/` 或 `mygo.json`） | `runtimes/config/config.toml` | `runtimes/` |
| `MAGO_RUNTIMES` 指定 | 该目录下 `config/config.toml`（目录名为 `runtimes` 时）或 `config.toml` | 该目录 |

配置与数据遵循 XDG 规范：设置了 `XDG_CONFIG_HOME` / `XDG_DATA_HOME` 时优先使用。相对路径统一基于**数据目录**解析。

| 配置键 | 默认值 | 说明 |
|--------|--------|------|
| `download.dir` | `./downloads` | 下载文件目录 |
| `download.rate_limit_kb` | `0` | 下载限速 KB/s，`0` 不限速 |
| `network.listen_port` | `42069` | BT 监听端口，`0` 随机 |
| `network.enable_upload` | `true` | 是否允许上传 |
| `network.max_peers` | `50` | 每个 torrent 的最大 peer 数 |
| `network.magnet_timeout_sec` | `120` | 元数据等待超时秒数 |
| `storage.state_db` | `./state/state.db` | 状态库路径 |
| `storage.completion_dir` | `./completion` | piece 完成度目录 |
| `storage.save_torrent` | `true` | 是否导出 `.torrent` |
| `storage.torrent_dir` | `./torrents` | 种子文件目录 |

修改配置后需重启程序；限速无法在运行中动态调整。

## 国际化与语言

内置 **简体中文（zh-CN）** 与 **English（en-US）**，界面、菜单、托盘、通知、对话框、CLI 输出、日志与默认配置注释全部走同一套翻译。

**语言优先级**（从高到低）：

1. `MAGO_LANG` 环境变量，例如 `MAGO_LANG=en-US runtimes/bin/mago list`；
2. 设置界面里选好的语言（保存在 `runtimes/state/state.db` 的 `settings.language`，CLI 也沿用）；
3. 系统语言：Unix/macOS 读 `LC_ALL` / `LC_MESSAGES` / `LANG` / `LC_CTYPE`，Windows 调 `GetUserDefaultLocaleName`；`C` / `POSIX` 这类中性 locale 会被跳过；
4. 兜底 `zh-CN`。

桌面端在「设置 → 外观 → 语言」切换后**立即生效**（菜单与托盘会同步重建），并写入状态库；首次运行按系统语言自动选择。命令行可直接用环境变量临时覆盖，不需要改配置。

**新增一种语言**（无需改动任何 Go 代码）：

1. 复制 `internal/i18n/locales/en-US.json` 为 `internal/i18n/locales/<语言代码>.json`（如 `ja-JP.json`）；
2. 翻译所有值，保持 **key 集合与 `en-US.json` 完全一致**，占位符（`%s` / `%d` / `%%`）数量也必须一致；
3. 修改 `_meta.name`（设置界面里的显示名）与 `_meta.fallback`（缺失文案时的回退语言，默认 `en-US`）；
4. 重新构建即可。`embed.FS` 会自动发现 `locales/*.json` 并注册到语言列表。

`en-US` 是基准语言，所有 key 必须在其中定义。运行时缺失的 key 会按「当前语言 → 声明的 fallback → 基准语言 → key 本身」回退，并可通过 `i18n.MissingKeys()` 排查。`go test ./internal/i18n` 会自动校验：各语言 key 集合一致、占位符数量一致、源码中引用的每个 key 都已定义——新增语言漏译会直接测试失败。

> 注：MyGo 更新器的提示语言在进程启动时按当时的语言确定，切换界面语言后重启即可同步。

## 数据、导入导出与隐私

- 任务、设置与搜索历史都在 `runtimes/state/state.db`（SQLite WAL）；窗口位置由 MyGo 单独保存。
- UI 的“导出磁力列表”写出纯文本 magnet 列表，可在另一台机器用“导入磁力列表”恢复任务。
- 没有账号、云同步、遥测或崩溃上报；网络访问只用于 BT 下载、种子元数据与更新检查。

## 构建与发布

```bash
./scripts/dev.sh check                 # 格式、测试、vet、构建
./scripts/dev.sh build                 # 构建 mago 与 magdown 到 runtimes/bin
./scripts/dev.sh ui-dev                # MyGo 开发模式运行桌面界面（推荐入口）
./scripts/dev.sh ui-build              # MyGo 打包到 build/
./scripts/dev.sh package v1            # 打包 CLI 到 dist/
```

`mygo dev` 请用 `./scripts/dev.sh ui-dev` 启动：脚本内部调用 `go tool mygo dev`，不要求全局安装 `mygo` 命令，额外参数会透传。开发构建使用独立的 `runtimes/dev/` 存放配置、数据库与完成度记录，并自动改用随机监听端口，因此可以与正式版同时运行、互不占用文件锁和端口。也可用 `MAGO_RUNTIMES` 环境变量显式指定运行时根目录。

应用内更新需要签名密钥：

```bash
sh scripts/keygen.sh                   # 生成 .update-keys/（已忽略）
sh scripts/build.sh                    # 构建并生成 update-*.json
```

生成后把 `mygo.json` 中的 `updates.publicKey` 与脚本输出保持一致，并把私钥配置为仓库 secret `MYGO_UPDATER_PRIVATE_KEY`。私钥一旦丢失，已安装的应用将无法再收到更新。`.update-keys/` 已被 `.gitignore` 排除。

### 持续集成（`.github/workflows/ci.yml`）

`push` 到 `main` / `master` 或提交 PR 时：

1. 在 Ubuntu、macOS、Windows 三个系统上跑 `gofmt` 检查、`go vet ./...`、`go test ./... -count=1` 与 `go build ./...`。测试里包含 i18n 的「源码引用 key 必须已定义」校验，新增语言漏译会直接失败。
2. **CLI 冒烟**：构建 `mago` 与 `magdown` 两个入口，验证 `help` 可打印，并在隔离的 `MAGO_RUNTIMES` 下分别用 `MAGO_LANG=zh-CN` / `en-US` 执行 `list`，覆盖配置生成、状态库与语言切换。
3. **跨平台 CLI**：在 Ubuntu 上用 `CGO_ENABLED=0` 交叉编译 6 个目标（linux/darwin/windows × amd64/arm64）的双入口，产物上传为 `mago-cli` artifact。
4. **桌面包检查**：在 Ubuntu 上执行 `go tool mygo build -platform linux/amd64`，上传 `.deb` / `.tar.gz` / `install.sh` 作为 `mago-linux-amd64` artifact。

### 标签发布（`.github/workflows/release.yml`）

推送 `v<版本>` 标签后：

1. 校验标签与 `mygo.json` 的 `version` 一致；从 `CHANGELOG.md` 取出对应 `## <版本>` 段落作为 Release 说明（也会写进更新清单，显示在应用更新窗口）；再跑一次格式 / vet / 测试。
2. 检查仓库 secret `MYGO_UPDATER_PRIVATE_KEY` 是否存在——缺失时 `mygo build` 只会警告，会发出一个没有更新清单的 Release，因此提前失败。
3. 创建**草稿** Release（重复运行不会新建）。
4. 三个 job 并行打包：`darwin/arm64,darwin/amd64`（macOS runner）、`windows/amd64,windows/arm64` 与 `linux/amd64,linux/arm64`（Ubuntu runner，Windows 行会安装 NSIS）。用私钥签名更新包、生成 `update-<platform>.json`，并由 `mygo build -upload` 附上草稿。
5. 额外的 `cli` job 把 6 个平台的独立 CLI 压缩包（`magdown` + `mago` + README + 配置示例）上传到同一个草稿 Release。这是 mago 与纯桌面应用不同的地方：命令行本身就是交付物。
6. 人工检查草稿后发布，已安装的应用才会更新到该版本。

草稿默认**不自动发布**，用下面的命令发布并核对各平台更新源：

```sh
sh scripts/release.sh                 # 格式、vet、测试 + 带签名本地构建
sh scripts/release.sh --tag           # 额外打 v<版本> 标签并推送（触发发布流程）
sh scripts/release.sh --publish       # 流程跑完后发布草稿并验证更新源
```

`release.sh` 要求 `CHANGELOG.md` 中存在 `## <mygo.json 的 version>` 段落；改版本号时记得同时补上说明。Windows 上请用 Git Bash 执行，例如 `& 'C:\Program Files\Git\bin\bash.exe' -lc 'sh scripts/release.sh --tag'`；`.gitattributes` 已保证脚本按 LF 检出。

默认构建未做代码签名：macOS 应用会被 Gatekeeper 拦截，Windows 会显示 SmartScreen 提示。正式分发前，在 `mygo.json` 中配置 `macos.signingIdentity`、`macos.notarize` 与 `windows.certificate`，并按 [MyGo 的发布文档](https://github.com/egoist/mygo/blob/main/docs/distribution.md) 在 CI 中提供证书与公证凭据。

## 说明与限制

- 默认 CLI 构建约 20 MB；带调试符号的构建约 31 MB。`-trimpath -ldflags="-s -w"` 可减少约 32% 体积。
- 不做 GUI 种子制作面板、媒体播放器、账号或云同步。
- 磁力链接必须是包含 v1 infohash（`urn:btih:`）的有效 magnet URI。
- 下载速度由每秒 UsefulData 字节增量计算，首次采样为 `0 B/s`。
- 详情文件列表最多显示 100 行，日志最多显示 20 个文件名。
- 任务超时或添加失败时状态仍保留为 `downloading`，错误信息写入 `list` / 详情；下次启动会重试。

原始设计见 [docs/TODO.md](docs/TODO.md)。
