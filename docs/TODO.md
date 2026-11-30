# 磁力解析下载客户端 v1.0（Go + TOML 配置版）— 

## 一、技术栈

```
语言：Go 1.21+
BT 核心：github.com/anacrolix/torrent（纯 Go，无 CGO）
配置解析：github.com/BurntSushi/toml（DecodeFile 直接读文件，支持结构体标签）
状态持久化：database/sql + SQLite ,（纯 Go，无 CGO） 
要求： 除非必须，尽量少用三方库 。要求尽量实现  纯 Go，无 CGO
```

TOML 库选 `BurntSushi/toml`，因为它提供 `toml.DecodeFile(path, &cfg)` 一步读取文件，且能返回未匹配字段的元数据，方便校验用户配置是否有拼写错误。

---

## 二、TOML 配置文件设计（用户可修改）

程序启动时自动在可执行文件同级目录查找 `config.toml`，不存在则生成默认配置并提示用户修改。

```toml
# 磁力下载客户端配置
# 修改后重启程序生效

[download]
# 文件保存目录
dir = "./downloads"
# 下载限速（KB/s），0 表示不限速
rate_limit_kb = 0

[network]
# BT 监听端口，0 表示随机
listen_port = 42069
# 是否启用上传（建议保持 true，有助于获取 peer）
enable_upload = true
# 最大连接 peer 数
max_peers = 50

[storage]
# 状态数据库路径
state_db = "./state.db"
# piece 完成度持久化目录（断点续传关键）
completion_dir = "./resume"
```

**提示词中需明确**：`DownloadRateLimiter` 在 `ClientConfig` 中是一个 `*rate.Limiter`，配置为 `rate.NewLimiter(rate.Limit(rateKB*1024), burst)` 即可生效，`burst` 建议设为 1 MB。**限速无法在客户端运行中动态调整**，必须重启生效，这一点需在代码注释或启动日志中告知用户。

---

## 三、必须实现的核心功能

### 1. 配置加载模块
- 定义 Go 结构体，字段用 `toml:"..."` 标签映射 TOML 键
- `toml.DecodeFile("config.toml", &cfg)` 读取
- 若文件不存在，写入默认配置模板，提示“已生成 config.toml，请按需修改后重新运行”
- 若解析失败，打印错误并退出（不静默使用零值配置）

### 2. 磁力解析与下载
- 用配置中的 `dir`、`listen_port`、`rate_limit_kb` 构造 `torrent.ClientConfig`
- `client.AddMagnet(uri)` 后阻塞 `<-t.GotInfo()`，打印文件名、总大小、文件列表
- `t.DownloadAll()` 开始下载
- goroutine 每秒打印 `t.Stats()` 中的 `Progress`、`DownloadRate`、`ActivePeers`

### 3. 断点续传（关键）
断点续传依赖 **piece completion 持久化**。`anacrolix/torrent` 的 `storage` 包内置了 `NewSqlitePieceCompletion(dir)`（或 bolt 后端），用于记录哪些 piece 已完成。

在 `ClientConfig` 中设置：
```go
cfg.DefaultStorage = storage.NewFileWithCompletion(
    cfg.DataDir,
    completion, // 从 config.toml 的 completion_dir 初始化
)
```

程序启动时，用 SQLite 查询 `status = 'downloading'` 的任务，对每个 infohash 重新 `AddMagnet`。由于 completion 数据库已记录 piece 状态，库会自动跳过已完成的 piece，实现续传。

**状态表设计**（SQLite）：

| 字段 | 说明 |
|------|------|
| infohash | TEXT PRIMARY KEY |
| magnet | 原始链接 |
| status | downloading / completed / paused |
| added_at | 添加时间 |

### 4. CLI 命令（极简）

```
magdown add <magnet>       添加下载
magdown list               列出任务与进度
magdown resume <infohash>  恢复暂停/中断的任务
magdown pause <infohash>   暂停
```

用标准库 `os.Args` 判断子命令，不做复杂参数解析。

---

## 四、关键实现细节（写死在提示词中）

```go
// 从 TOML 配置构造 ClientConfig
cfg := torrent.NewDefaultClientConfig()
cfg.DataDir = tomlCfg.Download.Dir
cfg.ListenPort = tomlCfg.Network.ListenPort
if tomlCfg.Download.RateLimitKB > 0 {
    limit := rate.Limit(tomlCfg.Download.RateLimitKB * 1024)
    cfg.DownloadRateLimiter = rate.NewLimiter(limit, 1024*1024)
}
if !tomlCfg.Network.EnableUpload {
    cfg.NoUpload = true
}
```

**不要**在代码中硬编码任何用户可调参数，全部从 TOML 读取。`state.db` 和 `completion_dir` 同样来自配置。

---

## 五、明确不做

- 不做 GUI / Web 界面
- 不做种子制作、做种管理面板
- 不做运行中动态改配置（限速等需重启）
- 不做多用户、权限系统

---

## 六、精练版提示词（可直接复制给 AI）

> 用 Go 1.21+、`github.com/anacrolix/torrent`、`github.com/BurntSushi/toml` 实现磁力下载客户端 v1。
>
> **配置文件**：程序读 `config.toml`，若不存在则生成默认文件并提示。配置项包括：下载目录、限速（KB/s，0=不限）、监听端口、是否允许上传、最大 peer 数、状态库路径、piece 完成度目录。用 `toml.DecodeFile` 解析到结构体。
>
> **下载**：用配置值构造 `ClientConfig`，`AddMagnet` 后 `<-t.GotInfo()` 打印文件信息，`DownloadAll` 开始下载，goroutine 每秒打印进度/速度/peer 数。
>
> **断点续传**：用 `storage.NewSqlitePieceCompletion(完成度目录)` 创建 completion 实例，设置 `cfg.DefaultStorage = storage.NewFileWithCompletion(下载目录, completion)`。SQLite 存任务表（infohash、magnet、status），启动时查询未完成任务重新 `AddMagnet`。退出时清理资源。
>
> **CLI**：`add <magnet>` / `list` / `resume <infohash>` / `pause <infohash>`，用 os.Args 实现。
>
> 不做 GUI、不做种子制作、不做动态改配置。给出完整代码、go.mod、默认 config.toml 内容。

---

## 七、验收标准

- [ ] 首次运行自动生成 `config.toml`，修改下载目录后重启生效
- [ ] 修改 `rate_limit_kb` 后下载速度被正确限制
- [ ] `add` 磁力后 30 秒内出现下载速度
- [ ] 下载中 Ctrl+C，重启后 `resume` 不重下已完成 piece
- [ ] `list` 显示任务状态
- [ ] 所有用户可调参数均来自 TOML，代码中无硬编码
