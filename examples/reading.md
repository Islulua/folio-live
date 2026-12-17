# 写入完成之后，页面如何更新？

Folio 会在本地文件写入完成后通知读者。用这篇文档可以验证表格、代码、数学公式和时序图的离线阅读效果。

## 一次文档更新

```mermaid
sequenceDiagram
    participant A as 作者
    participant F as Folio
    participant R as 阅读器
    A->>F: 原子替换报告
    F->>F: 等待连续修改结束
    F-->>R: 推送变更路径
    R->>F: 重新读取当前文章
```

## 时间预算

从提交到展示的时间为 $T = t_d + t_s + t_r$。以下为举例说明，不代表跑分。

| 阶段 | 用时 |
| --- | ---: |
| 合并变更 | 60 ms |
| 服务处理与传输 | 10 ms |
| 浏览器渲染 | 20 ms |

$$
T = \sum_{i=1}^{3}t_i = 90\,\text{ms}
$$

## 检查清单

- [x] ~~手动刷新~~ 改为自动通知
- [ ] 修改本段内容并观察阅读位置

```python
def total_ms(samples):
    return sum(samples)
```

阅读[配套 HTML 示例](./example.html)，或查看[时间预算](#时间预算)。
