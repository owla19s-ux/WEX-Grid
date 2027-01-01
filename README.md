# WEX-Grid 0.3.1 · Windows x64 试用版
[工作台操作指南](docs/workbench.md)

[场景切换、字段目录和按需输出](docs/scenarios.md) · [150 条候选字段](docs/field-system-v0.1.md)

[可选的 Tailscale 远程访问与设备授权](docs/tailscale.md)

 
[0.2 文件交换与按编码接口](docs/exchange.md) · 无需启动服务也可双击 index.html 离线使用。

用网页整理文件需求和依赖，用 AI 维护同一份 JSON 设计。工作台不接触实际源代码。

[目录设置、升级和五项施工准备检查](docs/delivery.md)

## 启动与保存

1. 将压缩包完整解压到本机可写目录，双击 Start.cmd。首次启动默认在用户主目录的 WEX-Grid-Data 下分别建立 Projects 和 Exports。程序未签名。
2. 浏览器打开 http://127.0.0.1:8765 。从左侧选择板块创建子板块或格子。在右侧填写路径、需求和实现说明，选择依赖文件。箭头从当前文件指向依赖项。
3. 拖动格子调整位置，滚轮缩放。点击“保存工程”后再关闭网页。未保存的内容仅在当前页面中。网页关闭后服务继续运行，重新打开上面的网址即可。双击 Stop.cmd 停止本目录服务。
4. 只启动后台可运行 WEX-Grid.exe --background。服务固定使用 8765 端口，同一时间只运行一份。升级前停止服务并备份当前工程目录。

每个工程是一个 UTF-8 JSON 文件。需要手动拷入时先停止服务，文件名使用 1 至 48 个小写英文字母、数字、下划线或短横线，加 .json。工程显示名称支持中文。已有布局单独保存在 layout 中。请勿同时用外部编辑器和服务写同一文件。

## AI 接入

支持本机 Streamable HTTP 的 MCP 客户端可添加地址 http://127.0.0.1:8765/mcp 。默认仅监听本机，本机不需要密钥。本机其他程序也能读写，请勿将端口转发到公网。云端工具无法直接访问这个地址。

HTTP 客户端向 http://127.0.0.1:8765/api/工具名 发送 POST，Content-Type 为 application/json。参数与 MCP 工具相同。

| 工具 | 请求体 |
| --- | --- |
| list_projects | {} |
| get_design | {"project":"demo","code":"AB002"} 读取设计、上级说明、约束和关联 |
| get_project | {"project":"demo"}，可加 "code":"AB002" 查询单项 |
| save_project | {"data":{"name":"新工程","blocks":[],"cells":[]}} 新建 |

编辑现有工程先用 get_project 读取整份数据。修改后用 save_project 传回同一 project 和完整 data，保留 revision 以及其他字段。省略 layout 时保留同编码布局。改编码时用 HTTP get_project 加 "layout":true 读出布局，并同步更新布局键和所有依赖。版本冲突时先复制未保存的内容，重新读取后再合并。网页空闲时约每 2.5 秒检查一次更新。

## 从仓库构建

使用 Go 1.23，无外部依赖。在 Windows x64 仓库目录执行以下命令，随后运行 Start.cmd。

    go build -ldflags="-H windowsgui -s -w" -o WEX-Grid.exe .

[需求文档](docs/requirements.md) · [示例](examples/project.json)
