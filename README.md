# WEX-Grid 3.1 · Windows x64 开发版（未打包）
[3.1 工作台操作指南](docs/workbench.md) · 右键菜单、分层工程树、双击详情和浏览 / 编辑 / 专注模式。

首次安装可选择位置，工程、输出和备份目录在工作台设置。支持按工程授权远程密钥、局部增删与移动编码、逐字段配置五种场景。大工程回归可运行 python tests/scale.py。
[暂存区管理与 L00](docs/inbox.md) · 从首页快速记一句话，之后再分配工程、转入正式层级。
 
[工程维护、版本恢复和健康检查](docs/maintenance.md)

## 多工程协作
 
[板块结构锁和内容锁](docs/block-locks.md) · 在本机桌面选中已保存的板块可设置，AI 可读取状态，不能通过 HTTP 或 MCP 解锁。

- 点首页卡片或「工程与设置」中的工程下拉列表，在顶部打开标签。切换保留内存中的草稿、撤销历史、当前层、视角和折叠状态。标签可拖动排序。关闭有草稿的标签或退出后台前会提示。退出后不恢复未保存草稿。
- AI 每次通过接口保存成功后，桌面端收到变更通知。工作台也会每两秒检查工程索引，支持手动刷新。新工程出现时可点击通知打开。后台标签有变更时出现标记，切回后读取。AI 尚未提交的内容不可见。
- 浏览时自动更新当前工程并标亮变化的编码。编辑字段、拖动或打开对话框时暂缓读取。有本地修改时保留整份草稿，冲突时可「草稿另存」为新工程，或点「重新读取」放弃草稿。不同版本不会自动合并。
- 相机、选择和折叠是本地浏览状态。移动格子、改布局、内容及依赖属于工程修改。
- [Muse 代理接入和授权说明](docs/tailscale.md)

桌面版启动诊断见 `%LOCALAPPDATA%\WEX-Grid\startup.log`。首页使用应用内拦截的 wex-grid.invalid 地址，无需联网。窗口在页面初始化并收到后台往返确认后才显示就绪。若卡住，请记录顶部提示和最近一次启动日志。关闭窗口会保留在托盘，升级前需在托盘中退出。

安装需要 .NET Framework 4.8 和 [WebView2 Evergreen Runtime](https://developer.microsoft.com/microsoft-edge/webview2/)。安装程序未签名，默认安装到当前用户的 %LOCALAPPDATA%\Programs\WEX-Grid。升级或卸载前先从托盘退出。卸载保留目录设置和用户工程。源码构建见 desktop/build.ps1。

- 从桌面或开始菜单打开。关窗后留在托盘，双击恢复，右键可管理服务或完全退出。工程默认保存在 %USERPROFILE%\WEX-Grid-Data\Projects，输出在同级 Exports。旧版自定义路径需在目录设置中重新指定。避免两个版本同时写同一工程。
- 工作台通过子进程标准输入输出通信。本机 AI 默认使用 127.0.0.1:8765，接受无 Origin 的本机客户端请求。首页的 AI 设置可关闭或换端口，修改后同步更新客户端。端口冲突不会终止旧进程，也不会阻止桌面编辑。Tailscale 单独控制。
- 首页可打开 WEx 五层架构示例。堆叠、斜视可点击“视角”调整或右键拖动，Shift 微调。平铺用于编辑位置。示例为虚拟设计，保存后才成为独立工程。

[工作台操作指南](docs/workbench.md)

[场景切换、字段目录和按需输出](docs/scenarios.md) · [150 条候选字段](docs/field-system-v0.1.md)

[可选的 Tailscale 远程访问、独立密钥与指定设备授权](docs/tailscale.md)

 
[文件交换与按编码接口](docs/exchange.md) · 无需启动服务也可双击 index.html 离线使用。

用网页整理文件需求和依赖，用 AI 维护同一份 JSON 设计。工作台不接触实际源代码。

[目录设置、升级和五项施工准备检查](docs/delivery.md)

## 工程 JSON

工程默认位于 `%USERPROFILE%\WEX-Grid-Data\Projects`。有文件权限的工具可直接读取已保存的 JSON。接口支持按板块、编码和场景提取，省去传输整份工程。推荐通过接口修改，以保留版本检查、板块锁、备份和同步通知。

每个工程是一个 UTF-8 JSON 文件。需要手动拷入时先停止服务，文件名使用 1 至 48 个小写英文字母、数字、下划线或短横线，加 .json。工程显示名称支持中文。已有布局单独保存在 layout 中。请勿同时用外部编辑器和服务写同一文件。

## AI 接入

桌面端打开「AI 接入管理」可复制 Codex TOML、本机 MCP JSON，或给 Muse 签发长期密钥并复制含密钥的远程配置。重启后恢复授权，网络中断后自动重试。关闭程序只暂停监听，永久关闭请撤销授权。旧版临时密钥需要重新签发一次。

支持本机 Streamable HTTP 的 MCP 客户端可添加地址 http://127.0.0.1:8765/mcp 。默认仅监听本机，本机不需要密钥。本机其他程序也能读写，请勿将端口转发到公网。云端工具无法直接访问这个地址。

HTTP 客户端向 http://127.0.0.1:8765/api/工具名 发送 POST，Content-Type 为 application/json。参数与 MCP 工具相同。

### MCP 工具表

读写授权下的 `tools/list` 提供以下 22 个工具。只读密钥只能使用读取类工具。工程 ID 通过 `list_projects` 获取。参数均为 JSON，MCP 将结果序列化到 `content[0].text`，HTTP 直接返回 JSON。

| 工具 | 权限 | 参数和用途 |
|---|---|---|
| `list_projects` | 读 | `{}` 列出可访问的工程 |
| `get_project` | 读 | project，可选 code、layout。默认省略画布布局 |
| `save_project` | 写 | data 为完整工程。新建省略 project，更新提供 project 和 data.revision |
| `project_revision` | 读 | project，读取工程当前哈希 |
| `list_fields` | 读 | 可选 owner、scenario，列出字段定义 |
| `get_field_definition` | 读 | id，查询单个字段 |
| `get_design` | 读 | project、code，获取设计、上级说明、约束和关联 |
| `get_by_code` | 读 | project、code，获取单项及其 revision |
| `get_block` | 读 | project、code，读取板块和下级内容 |
| `update_by_code` | 写 | project、code、单项 revision、changes，仅替换传入字段 |
| `add_by_code` | 写 | project、工程 revision、items，批量添加格子或板块 |
| `move_by_code` | 写 | project、工程 revision、code、target，可附 position |
| `delete_by_code` | 写 | project、工程 revision、code，删除无下级且未被引用的编码 |
| `list_constraints` | 读 | project，可按 code 筛选。省略 code 返回约束表 revision |
| `set_constraints` | 写 | project、约束表 revision、constraints，替换全表 |
| `export_task` | 读 | project、code，返回单项任务与施工准备检查 |
| `health_check` | 读 | project，检查已保存的工程。issues 为问题，notices 为独立格子提示 |
| `list_inbox` | 读 | 可选 project，省略列出权限内的全部暂存，空字符串只查未归属 |
| `add_inbox` | 写 | text，可附 project、name、kind、fields。单工程密钥须指定其工程 |
| `update_inbox` | 写 | 原 project、id、条目 revision 和修改内容，可用 to_project 调整归属 |
| `delete_inbox` | 写 | 原 project、id、条目 revision，删除单条暂存 |
| `promote_inbox` | 写 | project、id、条目 revision、project_revision、code、layer，转为正式条目 |

读取单个设计可发送 `{"project":"demo","code":"AB002"}` 到 `/api/get_design`。修改字段先用 `get_by_code` 取版本，再调用 `update_by_code`。工程、单项、约束表和暂存条目的 revision 不能互换。遇到冲突先重新读取。整份修改要保留未知字段，不要将场景筛选结果整份写回。

暂存区快照与正式工程分开。首页「暂存区管理」可导出当前列表，桌面版另有「备份与恢复」。后台仅在本机保存最近 200 条成功工具调用摘要，不记录密钥、请求正文或工具返回内容。详见[维护说明](docs/maintenance.md)。

## 从仓库构建 Windows 桌面版

`go.mod` 声明 Go 1.22。构建 Windows x64 安装程序还需要 Windows PowerShell、.NET Framework 4.8 编译器及 NSIS。脚本会下载指定版本的 WebView2 SDK。在仓库根目录运行以下命令。

```powershell
go test ./...
.\desktop\build.ps1
```

[需求文档](docs/requirements.md) · [示例](examples/project.json)
