# 性能实验输入 v1

参照 assets/experiment.json。每份 JSON 对应一个工作负载、一种测量边界与一致环境。原始日志与 JSON 保留在非公开工作区，发布只包含经确认可见的 HTML。示例数字均为虚构，把 example 改为 false 前必须替换为自己的证据。没有数据时生成待测记录。

- title、goal、context、method、summary 用于说明目标、环境和判断。记录设备、软件栈、输入 shape/dtype、并发、预热、同步和计时边界、重复数与统计量。设备耗时与端到端耗时应分开报告。
- runs 第一项为固定基线。id 唯一且稳定；后续 parent 引用任意已存在的先前版本。check 取 pass、fail、pending，指正确性检查。source 写可复查的实验编号或版本引用。
- total_us 为独立测得的总延迟；modules_us 为同口径的各模块耗时。先统一为微秒，缺失时省略或填 null。可传单个汇总值，或原始样本数组（自动取中位数）。只在同一统计口径下比较。总耗时须为正，模块允许 0。模块重叠时不能相加。只对正确性通过的成对总耗时计算加速比（参照耗时 / 本版耗时）。
- hypothesis、change、analysis、decision、next 分别记录假设、改动、复盘、取舍、下一步。对照模板逐步补全，保留历史。summary 由作者依据数据填写，工具不擅自判定最优版本。

在写作目录运行，传入独立输出路径。用主技能中的发布脚本分别发布为同一项目下的两个稳定 slug。

```sh
python3 "$SKILL_DIR/scripts/performance.py" experiment.json compare compare.html
python3 "$SKILL_DIR/scripts/performance.py" experiment.json log log.html
```
