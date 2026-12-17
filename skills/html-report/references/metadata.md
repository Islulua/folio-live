# Folio 元数据

对文档库产物，在已知时填写 project、category、agent、type、tags、status、topic。避免推测来源或附带个人路径。status 推荐 draft、review、final。topic 使用同项目内稳定的专题名称。同一实验不同视图共享 topic。HTML 写在 head 中，每项一个 meta，标签用英文逗号连接。标题与描述仍用 title 和 description。

```html
<meta name="folio:project" content="demo">
<meta name="folio:category" content="性能">
<meta name="folio:agent" content="Codex">
<meta name="folio:type" content="kernel-compare">
<meta name="folio:topic" content="reduce-fp16">
<meta name="folio:tags" content="reduction,fp16">
<meta name="folio:status" content="review">
```

Markdown 可在开头写 YAML，标题和描述可省略，默认取首个一级标题与正文段。代码围栏只用于本文说明。

```yaml
---
title: 归约优化日志
project: demo
type: optimization-log
topic: reduce-fp16
tags: [reduction, fp16]
status: draft
---
```

性能脚本自动输出 folio:runs 摘要 JSON。只保留版本、父版本、正确性、延迟、手段与决策。完整数据保留在本地实验目录。
