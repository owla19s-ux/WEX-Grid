# 场景与字段目录

场景是当前窗口的查看和交接视角。它不会修改工程状态、布局或另一位使用者的选择。初始视角为“编写代码”。

## 在网页中使用

1. 选择需求设计、架构设计、编写代码、修改代码或测试验收。选中工程、板块或文件，在右侧编辑默认显示的字段。
2. “更多字段”中可展开已填内容或添加按需字段。选择“全部字段”可添加其他场景的内容。仅展开或选择字段不会写入空值。已有数组和对象保留 JSON 编辑方式。
3. 文件下的任务、记录和每条直接依赖的连接契约可以分别编辑。“查看已有信息与检查提示”可检查当前对象的原始信息和建议补充项。正式约束通过“约束”入口统一编辑，下级显示适用来源。
4. “字段目录”支持按对象、名称、字段编号、说明或英文键查询。展开可查看五个场景的显示规则。● 默认显示，△ 按需展开，— 当前场景隐藏。
5. “按场景输出”可选择整个工程、板块及后代、单个编码或单任务。勾选“包含按需字段”加入 △。需要备份、拆分或重新导入时，使用“JSON 交换”的原始数据功能。

[候选字段讨论稿](field-system-v0.1.md) 列出 12 组共 150 条定义。单字段的显示规则是依据类别矩阵做的首轮配置，可继续调整。早期允许文件只填写名称和描述，由界面分配编码，依赖初始为待确认。详见[五项施工准备检查](delivery.md)。

## HTTP 和 MCP

两种入口使用同一组 JSON 参数。省略筛选参数时保留完整读取行为。HTTP 示例使用 POST /api/get_by_code。

```json
{
  "project": "demo",
  "code": "AB002",
  "scenario": "编写代码",
  "include_optional": false
}
```

- get_project、get_block、get_by_code 和 export_task 支持 scenario、include_optional 和 fields。场景筛选不改变读取的对象数量。大型工程宜按板块或编码读取。
- fields 可以指定英文键或字段编号，如 `["requirements","F09-01"]`，优先于场景筛选。标识、名称、适用约束及已填写的待确认、冲突、阻塞等关键信息优先保留。筛选仅提取有数据的目录字段。扩展字段可从原始数据读取。
- get_by_code 返回 data 和以完整对象计算的 revision。筛选时 context 提供工程、上级板块及正式约束。get_block、export_task 也会保留相应上下文。
- list_fields 可选 owner、scenario、include_optional、fields。owner 可选 project、block、file、connection、task、record。get_field_definition 使用 `{"id":"F04-03"}`。modes 的五个符号与目录 scenarios 的顺序一致。
- 按场景下载的文件仅供阅读。接口返回的工程筛选结果带 projection 标记，不能用于 save_project。使用 update_by_code 提交具体变更，revision 取自刚才的读取结果。

```json
{
  "project": "demo",
  "code": "AB002",
  "revision": "替换为实际版本",
  "changes": {
    "requirements": "降雨时降低移动速度。",
    "task": {"goal": "补充暴雨边界行为"},
    "links": {"BA001": {"target": "降雨强度"}}
  }
}
```

文件上的 task 表示本次任务，record 表示当前记录，links 以直接依赖的目标编码为键。局部更新只替换提交的任务、记录和各连接的指定字段。数组仍整体替换。上述对象用于描述设计，不会执行命令或访问源码。

## 维护

字段目录内嵌在 index.html 的 catalog 数据段。离线网页和 Go 服务直接读取同一份定义。调整目录后运行 go test ./...，重新构建服务以更新嵌入的页面。
