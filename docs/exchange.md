# 0.2 · 用编码交换工程设计
 
场景读取及嵌套字段局部修改详见[场景与字段目录](scenarios.md)。

工程数据可以独立使用。双击 index.html，在“JSON 交换”里粘贴或多选文件。离线保存会下载 JSON；从本地服务打开时，保存写入当前工程目录，交付快照写入独立的输出目录，详见[目录设置和施工准备检查](delivery.md)。两种方式都无需模型、密钥或联网。

## 文件与合并

- 工程沿用 name、blocks、cells、layout，并可增加 description、constraints 和其他字段。blocks 保存板块，cells 是文件设计条目，编码决定层级。坐标可省略，网页自动排布。
- 单条示例可粘贴到空白工程。缺少的上级板块会按编码补建。依赖必须能在当前工程或本次导入的文件中找到。
  
```json
{"id":"AB003","name":"验证身份","file":"src/auth.ts","requirements":["拒绝过期凭证"],"acceptance":["过期时返回未授权"],"dependencies":[]}
```
- 整体导出保留布局。拆分输出索引、各一级板块及可选布局。选中板块可以继续按直属子板块拆分。索引记录文件清单，跨板块引用仍用编码。还原时同时选择这一组文件。单独导出的板块可合并回原工程。
- 新开工程和合并草稿分开操作。合并以编码匹配，已有字段只在输入明确提供时更新，数组整体替换。未提交的编码不会被删除。先检查冲突，再确认写入草稿。导入失败保留原数据。拆分文件是交换快照，后台仍以每工程一份 JSON 保存。
- 单编码原文可回写。任务包只读，包含主编码、上级说明、约束、直接依赖和反向引用摘要，不递归复制工程。每次只交付一个主任务。

## 约束

工程 constraints 数组中的每项包含唯一 id、targets 和 content。例如
`{"id":"R01","targets":["A","B002"],"content":"不得直连数据库"}`。
星号 * 表示全工程。板块目标覆盖所有后代。条目自身的 constraints 可另存局部说明。系统负责记录和收集，不自动判定是否满足约束。

## 本机接口

HTTP POST /api/工具名 和 MCP 使用相同参数。每项都要传 project（list_projects 和新建工程除外）。

| 工具 | 附加参数及结果 |
| --- | --- |
| get_by_code | code，返回 data 和该对象的 revision |
| update_by_code | code、revision、changes。按字段更新 task、record、links，其他字段以顶层键替换，禁止更改 id |
| get_block | code，返回本板块、全部后代及涉及的约束 |
| export_task | code，返回单任务 JSON |
| list_constraints | 可选 code，省略时返回全部约束及约束列表版本 |
| set_constraints | constraints 数组和列表 revision，替换正式约束列表 |

例如先调用 get_by_code 获取 AB002 的版本，再提交
`{"project":"demo","code":"AB002","revision":"读取到的版本","changes":{"description":"检查凭证有效期"}}`（编码须在对应工程中存在）。版本不一致时重新读取并核对变更。局部写入以对象为单位，整份保存继续校验工程版本。默认仅监听本机，可选开启 [Tailscale 远程访问](tailscale.md)。未提供历史记录或源码执行功能。

## 0.7.0 局部结构操作

HTTP POST /api/工具名 与 MCP 使用相同参数。先用 project_revision 传 project 取得工程 revision。以下每次提交都带 project 和最新工程 revision，成功后使用返回的新 revision。与 update_by_code 的单编码版本分开使用。

- add_by_code 的 items 为数组，例如 `[{"id":"Z"},{"id":"Z001","dependencies":[]}]`。默认名称取编码。整批通过校验才保存。
- move_by_code 传 code 和 target，例如 Z 改为 Y，子编码 Z001 也会改为 Y001。同步结构化依赖、契约索引、板块关系、约束目标、画布跳转和布局。自由文本、源文件及路径不变。只调整位置时 target 与 code 相同，可附 position，例如 `{"x":100,"y":50}`。
- delete_by_code 传 code，不级联删除。先处理下级和其他编码对它的引用。
- 结构操作遵守板块锁，受限密钥仍须有该工程的写权限。冲突时重新读取再判断。
