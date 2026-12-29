# Shiri · 拾日

Shiri 是一款本地工作记录和报告工具。选择项目目录后，它会从本地 Git 提交和已结束的 Codex 会话中整理工作小结。你也可以直接补记会议、沟通和未提交的工作。

桌面端采用 Rust、GPUI 和 GPUI Kit，macOS 和 Windows 共用界面。Go 本机服务负责采集、整理和存档，数据保存在 SQLite。桌面端不嵌入浏览器，另保留可选的[本地网页](http://127.0.0.1:3334/)。

![工作周报和月历，使用独立示例数据](docs/report.png)

## 开始使用

1. 打开 Shiri，进入「设置」。新安装的采集目录默认为空。添加需要整理的项目目录，按需开启 Git 和 Codex，保存后检查同步状态。
2. 在左侧月历中选择日期。圆点表示当天有纳入报告的记录。可以补记工作、编辑原始记录的显示内容、排除重复项或校订当天小结。
3. 打开「工作报告」选择周、月、季或年。周报有精简、标准和详细三档。点日期下的「校订」可以修改以后生成周报时使用的小结。
4. 通过「核对明细」检查原始材料。可以复制纯文本、导出 Markdown，或编辑本次报告后存档。
5. 「报告存档」按报告类型及自然周期分组。相同正文重复保存不会新增版本，正文不同的版本可以在详情中逐版查看或继续编辑。

## 构建

需要 Go 1.25 或更新版本和近期的 Rust stable 工具链。建议直接使用英文项目路径。首次构建需下载依赖，日常使用不需要数据库服务器或模型服务。

### macOS

需要 macOS 14 或更新版本、Xcode 命令行开发工具和 Python 3。仅构建当前架构的应用可运行以下命令。

```sh
./native/build.sh
open dist/Shiri.app
```

也可以运行 `./install.command` 安装到当前用户的 `~/Applications/Shiri.app`，并安装登录时启动的本机采集服务。使用 `open.command` 恢复服务并打开应用，`stop.command` 暂停登录服务，`backup.command` 备份并校验数据库。

构建同时支持 Apple 芯片和 Intel 的通用应用时，先安装两个 Rust 目标，并为输出选择尚不存在的路径。

```sh
rustup target add aarch64-apple-darwin x86_64-apple-darwin
SHIRI_UNIVERSAL=1 ./native/build.sh "$PWD/dist/Shiri.app"
```

### Windows

建议使用 Windows 10 或 11 x64。原生构建需要 MSVC C++ 生成工具、Windows SDK（含 fxc.exe）以及 Rust MSVC 工具链。在项目根目录的开发者 PowerShell 里执行以下命令。

```powershell
rustup target add x86_64-pc-windows-msvc
./scripts/build-windows.ps1
```

解压 `dist/Shiri-windows-x64.zip` 后运行 `Shiri.exe`，保留同目录的 `shiri-service.exe`。便携版会启动自己的本机服务，退出时关闭它。采集 Git 需要本机安装 Git，并设置本人邮箱。

如果当前 Windows 图形环境无法创建桌面窗口，可运行 `open-web.cmd` 使用本机网页。它会复用正在运行的服务，或在相同数据目录中启动一个服务窗口。需要保持该服务窗口开启，关闭后停止本次采集。

## 数据和隐私

| 内容 | 说明 |
| --- | --- |
| macOS 数据目录 | `~/Library/Application Support/Shiri/` |
| Windows 数据目录 | `%LOCALAPPDATA%\Shiri\` |
| 数据库 | `shiri.sqlite`，两个平台使用同一套表结构 |
| 配置 | `config.json`。可参考 [config.example.json](config.example.json) |
| 备份 | 在「设置」中使用「备份数据库」，生成通过完整性检查的 `backups/*.sqlite` |
| 同步 | 启动时、按设置的分钟间隔、手工同步时检查本机来源 |
| 浏览器 | [报告](http://127.0.0.1:3334/#report) · [记录](http://127.0.0.1:3334/#home) · [存档](http://127.0.0.1:3334/#history) · [设置](http://127.0.0.1:3334/#sources) |

- Git 按仓库本人邮箱和附加邮箱匹配本地可见引用，读取标题和正文摘录。合并提交和跨仓同一提交默认排除。不会自动拉取或推送代码。
- Codex 只采集所选目录下会话的标题和已结束轮次的最终答复摘录。跳过子任务、提示词、工具输出和代码块。自动脱敏不能保证覆盖所有情况，分享前请核查。
- 缩小采集范围、关闭来源或删除本地仓库不会清空已入库的历史。项目别名可以把前后端仓库归到同一个项目。可选的 `preferred_path` 用于优先选择重复提交的仓库来源。
- 所有日期按北京时间归档。自然周从周一至周日，未结束的周期只读取截至当天的记录，周末有工作也会收录。空白工作日没有扣除节假日。
- 自动稿按本地规则选择完整事项，尽量合并同一任务，保留测试结论和限制条件。相似描述有时仍需人工复核。工作记录发生变化后，旧校订会标记为待复核。审核前周报使用最新自动稿。长周期报告使用单条记录归纳。
- 服务只监听 `127.0.0.1:3334`，没有单独的登录认证。仅在可信的个人设备上使用。SQLite 文件和导出的素材含工作信息，请勿将它们提交到公开仓库。
- 「复制润色指令」仅写入剪贴板。应用不会自行调用外部模型。若将指令交给其他工具执行，请自行确认资料范围。

### 旧版迁移

从原 macOS 登录服务升级时，安装脚本会在首次切换前备份原后台程序、配置、启动文件和 PostgreSQL 数据库，并调用 [迁移脚本](scripts/import_postgres.py) 逐字段核对。仅迁移旧库时需要 `psql`、`pg_dump` 和 `pg_restore`。原库不会被删除。脚本拒绝覆盖已有 SQLite 文件。

### 本机命令

在运行目录中执行 `./shiri material week YYYY-MM-DD` 可以只读获取指定周的 JSON 素材。周期参数也支持 `month`、`quarter`、`year`。Windows 便携版可在应用打开时读取本机 `/api/material` 接口。

## 开发和验证

```sh
go test ./...
go vet ./...
go test -race ./...
node --check web/app.js
cargo fmt --manifest-path desktop/Cargo.toml --all --check
cargo test --manifest-path desktop/Cargo.toml --locked
cargo clippy --manifest-path desktop/Cargo.toml --locked --all-targets -- -D warnings
```

Go 测试使用临时目录、临时 Git 仓库和 SQLite 文件。日常开发可以在独立目录启动编译好的服务，然后用 `cargo run --manifest-path desktop/Cargo.toml` 调试桌面端。请勿将试验数据写入日常使用的数据库。

界面使用 [GPUI](https://gpui.rs/) 和 [GPUI Kit](https://gpui-kit.com/)。图标许可见 [Lucide](native/LICENSE-LUCIDE.txt)，英文字体许可见 [Instrument Sans](web/fonts/OFL.txt)。
