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
│   ├── config/           # 数据目录解析、设置表读写、默认参数
│   ├── diagnose/         # 可插拔网络自检（CLI / 界面共用报告）
│   ├── downloader/       # BT 客户端、下载与进度上报
│   ├── format/           # 输出格式化
│   ├── i18n/             # 国际化：翻译、语言检测、运行时切换
│   │   └── locales/      # zh-CN.json / en-US.json（新增语言放这里）
│   ├── netboost/         # 公共 tracker 清单、来源增强与连通性探测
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
│   ├── downloads/        # 下载文件
│   ├── state/            # state.db（同时保存界面设置）
│   ├── completion/       # .torrent.bolt.db
│   └── torrents/         # 导出的 .torrent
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

配置统一保存在界面设置中，程序**不读取也不生成 `config.toml`**，因此装在只读目录（如 `/opt`）里也能正常使用。下载目录、限速、上传与种子导出在「设置 → 下载」里修改，重启后生效。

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
- **网络与连接**：自动补充 tracker、DHT / PEX / UPnP 端口映射、元数据等待时间、自定义 tracker 清单导入、「立即补充来源」、一键检测并清理失效 Tracker 与「网络诊断」。
- **托盘**：显示托盘图标、关闭窗口时留在托盘。
- **数据**：数据库路径与大小、`VACUUM` 整理、磁力列表导入/导出、清空搜索历史。
- **更新**：自动检查、自动下载安装、立即检查；不支持自替换的安装方式会打开发布页。
- **关于**：版本信息。

## 磁力历史与重复添加

`history` 保留所有添加过的磁力；重复 `add` 同一磁力时不会询问用户，而是：

- 更新记录、状态改为 `downloading`、进度字段归零；
- 保留首次添加时间与首次完成时间，累加添加次数；
- 已完成 piece 记录在数据目录的 `completion/`，不会整体重新下载，只会重新获取元数据并校验；
- 打印明确提示；若只想恢复任务，使用 `resume` 或界面中的“恢复下载”。

## 多任务并发

支持。一次会话由一个 `torrent.Client` 管理多个 torrent，各自独立获取元数据与下载，进度逐秒上报。注意：

- CLI 的 `add` / `resume` / `start` 会把所有 `downloading` 任务一起加载。
- `pause` 只改数据库状态；CLI 会话中需按 Ctrl+C 退出后重新启动，界面中暂停会立即从当前会话移除任务。
- 每个 torrent 的 peer 数受「最大 peer 数」设置限制（默认 50）。

## 种子文件（.torrent）导出

magnet 链接只含 infohash。程序通过 DHT / tracker 取回元数据后，按标准格式写入数据目录 `torrents/<infohash>.torrent`。写入采用临时文件 + 原子重命名，已存在的非空文件不覆盖。冷门资源若取不到元数据，则不会生成种子文件。在「设置 → 下载」关闭「导出种子」可停用，不影响下载和断点续传。

## 配置项

**没有 `config.toml`，也不会生成。** 所有用户可调项都保存在界面设置里（状态库 `state.db` 的 `settings` 表），和主题、语言、剪贴板等设置用的是同一套持久化；命令行启动时读取同一份数据。`mago config` 可查看数据目录与当前生效的下载设置。

| 场景 | 数据目录（下载 / 状态库 / 完成度 / 种子 / 设置） |
|------|--------------------------------------------------|
| 系统安装（deb / dmg / installer） | Linux `~/.local/share/mago/`；macOS `~/Library/Application Support/mago/`；Windows `%LOCALAPPDATA%\mago\` |
| 源码 / 便携（存在 `runtimes/` 或 `mygo.json`） | `runtimes/` |
| `MAGO_RUNTIMES` 指定 | 该目录 |

数据目录遵循 XDG 规范：设置了 `XDG_DATA_HOME` 时优先使用。只读的安装目录（如 `/opt`）不会被写入。

| 界面设置 | 默认值 | 说明 |
|----------|--------|------|
| 下载目录 | `<数据目录>/downloads` | 可在「设置 → 下载」里选任意目录 |
| 下载限速 | `0`（不限速） | KB/s，重启后生效 |
| 监听端口 | `42069` | `0` 表示随机；开发构建自动使用随机端口 |
| 允许上传 | 开启 | 关闭可能影响获取 peer |
| 最大 peer 数 | `50` | 每个 torrent 生效 |
| 元数据超时 | `300` 秒 | 新设备 DHT 冷启动需要更久；等待期间每 30 秒上报「正在寻找来源」 |
| 状态库 | `<数据目录>/state/state.db` | 由代码决定，不可修改 |
| 完成度目录 | `<数据目录>/completion` | 断点续传关键，BoltDB 无 CGO |
| 导出种子 | 开启 | 元数据就绪后写出 `.torrent` |
| 种子目录 | `<数据目录>/torrents` | 导出的种子文件 |
| 自动补充 tracker | 开启 | 磁力链接不带 tracker 时自动加入内置公共清单 |
| DHT / PEX / 端口映射 | 均开启 | 找 peer 的三条路径，受限网络可单独关闭 |
| 自定义 tracker | 空 | 从文本文件导入，每行一个，支持 `#` 注释 |
| 失效 tracker 清理 | 手动一键 | 探测后自动停用不可达地址，结果可逐条查看，支持恢复内置清单 |

在界面里修改上述参数后需**重启程序**（限速无法在运行中动态调整）；自定义 tracker 清单可用「立即补充来源」对运行中的任务即时生效。

## 网络与故障排查

新电脑 / 新网络里第一次下载磁力长时间 0 速度，通常**不是程序坏了**，而是还没找到 peer：磁力链接常常只带 infohash、不带 tracker，只能靠 DHT 慢慢建立路由表；若网络又限制 UDP 或路由器没放行端口，就一直等不到来源。

程序默认已经做了这些，**普通用户无需额外配置**：

- DHT、PEX、UPnP 端口映射全部开启；
- 加入任务时自动给不带 tracker 的磁力链接补充内置公共 tracker 清单；
- 元数据等待时间 300 秒，期间每 30 秒打印「正在寻找来源（DHT 节点 / 活跃 peer）」，不会看起来像卡死；
- 数据目录落在用户目录，只读安装位置不写任何文件。

**一键诊断**：桌面端「设置 → 网络与连接 → 网络诊断」或「显示 → 网络诊断」；命令行：

```bash
mago doctor           # 人读报告，含每项结论与处理建议
mago doctor --json    # 结构化报告，便于脚本处理或反馈问题
```

诊断会检查数据目录可写、TCP 监听、DNS 解析、出站 TCP、DHT（UDP）双向、tracker 清单、每个 tracker 的连通性、当前会话的 DHT 节点 / peer 状态与失败任务，并给出对应建议；报告可一键复制。`doctor` 不启动 BT 会话，不会与正在运行的桌面端抢端口。

**一键检测并清理失效 Tracker**：公共 tracker 会随时间关停或换端口，内置清单按 2026 年公开活跃列表维护，但仍可能过期。点「设置 → 网络与连接 → 检测并清理失效 Tracker」，程序并发探测当前生效的每个地址（HTTP 拿到任意响应即算存活，UDP 走 BEP 15 connect 握手），在弹窗里逐条显示可用 / 失效 / 超时，并自动停用失效项：自定义项直接从清单移除，内置项写入设置表的排除表（`disabledTrackers`），新任务立即生效。窗口里还有「重新检测并清理」与「恢复内置清单」。

清理带保护，避免一次网络抖动把来源清空：只停用「不可达」项（超时不删）；HTTP 全灭判为本机网络异常、UDP 全灭但 HTTP 正常判为网络限制 UDP，两种情况都不清理；且始终至少保留 2 个来源。检测只判断服务是否可达——tracker 是否收录了某个资源是另一回事，找 peer 仍主要依赖 DHT / PEX；已加入运行中任务的 tracker 需重启才能移除。

**仍然没速度时按顺序排查**：

1. 等 2–5 分钟，让新设备建立 DHT 路由表。
2. 在系统防火墙中放行 mago 的入站连接（默认 TCP `42069`）；路由器后开启 UPnP 或手动转发该端口。
3. 若诊断显示 UDP 不通，保持「自动补充 tracker」开启，并优先添加 HTTP/HTTPS 自定义 tracker。
4. 点「检测并清理失效 Tracker」，把已关停的地址从清单里去掉。
5. 换一个热门磁力链接验证；冷门资源可能已无做种者。
6. 点「立即补充来源」或重启程序，让新设置生效。

**自定义 tracker**：准备一个纯文本文件，每行一个 `http(s)://` 或 `udp://` announce 地址，支持空行与 `#` 注释，用「从文件导入」载入。清单保存在设置表里，方便维护与分享。

**扩展方式**：诊断项是 `internal/diagnose` 中注册的一组 `Check`，新增检查只需实现接口、追加到 `DefaultChecks()` 并补 `doctor.<id>.*` 文案，CLI 与界面会自动展示，无需改 UI 代码。内置 tracker 清单与探测逻辑在 `internal/netboost`，替换数据来源只需改 `Config.AllTrackers()`；`ProbeAll` / `PlanCleanup` 是纯函数，界面与 CLI 诊断共用同一套结论和防误删规则。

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
