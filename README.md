# Folio Live

在 Linux 上写 HTML 和 Markdown，在浏览器里读。把报告放入一个目录，Folio 就会收录标题、摘要与正文。按更新时间浏览、按目录过滤、输入多个词搜索，阅读时跟随文档更新。无需前端构建、外部字体、数据库或内容发布 API。

## Linux 一键安装

在运行 Agent 的 Linux 账户下解压离线包，进入 folio-live 目录。技能已经嵌入二进制，安装无需联网或 sudo。

```sh
./folio-live init
./folio-live doctor
```

确认计划后，默认创建 ~/html-docs，初始化 Git，开启发布脚本的本地自动提交，接入 Claude Code 和 Codex，并启用监听 127.0.0.1:8080 的 systemd 用户服务。已有独立 Git 库会开启同一配置。请先配置 Git 作者和邮箱。服务只读文档，使用 SSH 转发访问。安装后重新打开 Agent 会话。

| 场景 | 命令 |
|---|---|
| 只预览计划 | `./folio-live init --dry-run` |
| 无交互安装到自定义目录和端口 | `./folio-live init --yes --root "$HOME/reports" --port 8088` |
| 无 systemd 或不使用 Git | `./folio-live init --service=false --git=false`，然后运行 `./folio-live` |
| 只安装 Claude Code 技能，跳过全局指引 | `./folio-live skill install --agents claude --instructions=false` |
| 检查单个 Agent | `./folio-live skill status --agents codex` |
| 使用新二进制更新技能 | `./folio-live skill update` |
| 跳过所有 Agent 集成 | `./folio-live init --agents none` |

重复执行 init 可以更新服务和技能，使用自定义端口时请再次指定端口。关闭选项只跳过对应步骤，不卸载已有配置。部分步骤失败时已完成的步骤保留。doctor 检查时可传入相同的 --agents 和 --instructions。文档目录保存在 ~/.config/folio-live/root，命令行 -root 优先，其次是 HTML_DOCS_ROOT。离线包 start.sh 用于单独预览样例。

## 手动启动

需要 Go 1.25+ 编译，运行只需一个二进制文件。Linux x86-64 也可以在 GitHub Actions 成功的 Linux 构建中下载产物，解压并赋予可执行权限。

```sh
git clone https://github.com/Islulua/folio-live.git
cd folio-live
CGO_ENABLED=0 go build -trimpath -o folio-live .
mkdir -p ~/html-docs/demo
cp skills/html-report/assets/example.html ~/html-docs/demo/welcome.html
./folio-live
```

默认访问 http://127.0.0.1:8080 。可用环境变量 HTML_DOCS_ROOT 或参数 -root 指定已有目录。将 HTML 和相邻资源一起复制，例子如下。

```text
~/html-docs/
  notes.html
  systems/
    scheduling/
      index.html
      assets/diagram.svg
```

每个 .html、.htm、.md 或 .markdown 都是独立文章。首层目录作为分类，隐藏路径和 assets 子树不收录。推荐 UTF-8、title、meta description 和带稳定 id 的标题。优先相对路径。将图片等资源先写好，再发布引用它们的文章。资源单独变化时请手动刷新。

## 离线使用与多目录

从 Linux CI 下载 folio-live-offline-linux-amd64，先解开外层 ZIP，再解开 tar.gz，在解压目录执行 ./start.sh。默认显示示例，使用自己的目录可运行以下命令。

```sh
HTML_DOCS_ROOT="$HOME/html-docs" ./start.sh
# 或使用多个命名文档库。指定 -mount 后忽略 -root
./start.sh -mount notes="$HOME/notes/docs" -mount work="$HOME/work/docs" -history 20
```

请使用不重叠的专用文档目录。不要把缓存放到服务目录内。分开部署不同内容时建议使用不同端口，避免浏览器沿用同路径偏好。

## 阅读与版本

- 首页按文档库、目录、格式、项目、Agent、报告类型、标签、阶段、专题、更新时间组合筛选。Ctrl/Cmd + K 聚焦搜索。收藏、最近 300 篇的阅读位置和排版偏好按当前浏览器站点存储。更新筛选只显示上次访问之后修改的文章。
- [Markdown 阅读器](reader/README.md) 使用暖纸色、炭灰和陶土橙，支持离线图表、公式、代码和源码切换。已有 HTML 保留原样。阅读页可收起文档列表，显示进度，选择实时刷新、阅读模式提示或始终跟随末尾。通过段落指纹短暂标记新内容，最多比较前 5000 个段落等元素。Linux 可提示直接写入，原子替换时仅看到完成事件。断线重连时会重新确认当前文档。
- 历史来自服务自动保存的本地压缩快照，独立于 Git。不超过 2 MiB 的文章默认保留最近 20 个版本，可通过 -history N 调整，0 关闭。快照在系统用户缓存目录 folio-live 下，删除文档或禁用历史不会清空旧缓存。访问服务的读者也可查阅当前文档的历史。敏感内容建议关闭历史。高写入压力下快照队列满会记录告警并跳过，不作为备份。
- 历史支持任选两版对比，Markdown 比较源码，HTML 比较文字内容，预览不执行旧脚本。两版文本合计超过 512 KiB 或 6000 行请使用 git diff。历史不读取 Git 记录。
- [元数据示例](skills/html-report/references/metadata.md) 同时适用于 HTML 和 YAML Front Matter。性能专题按库、项目和专题取最新结构化报告显示各轮延迟、最优正确版本、累计加速和相对父版本变化。不同测试条件使用不同专题，汇总以报告内嵌数据为准。

## 本地 Git 管理

使用独立文档库按需开启。先确保本地已配置 Git 作者信息。以下命令仅用于新建库，已有库只需设置最后一行。

```sh
mkdir -p ~/html-docs
git -C ~/html-docs init
git -C ~/html-docs config --local folio.autocommit true
```

[发布规则](skills/html-report/references/git.md) 由 Agent 和发布脚本执行。仅开启后，脚本自动为本轮新增或更新的入口文件创建本地提交，保留无关暂存内容，不推送。服务始终不向 Git 写入。手动保存、未接入该脚本的 Agent 以及外部资源不会自动提交。要停用时设置 folio.autocommit false。

## 跳板机阅读

在跳板机终端运行 SSH 转发，浏览器访问 http://127.0.0.1:8080 即可。

```sh
ssh -N -L 8080:127.0.0.1:8080 user@linux-host
```

若跳板机能直连开发服务器的私网 IP，可在 Linux 上指定地址，再从跳板机访问对应的 IP 和端口。以下地址仅为示例。

```sh
./folio-live -listen 10.0.0.8:8080 -root ~/html-docs -debounce 60ms
```

**访问边界**：服务只读，无登录、无 TLS。直连前请通过防火墙限制来源或使用带认证的反向代理。不要暴露到公网。根目录中的非隐藏文件均可能被访问，只放允许阅读的内容，不要直接指向代码仓库、家目录或含有秘密的目录。仅托管可信报告。报告使用浏览器 sandbox 并允许脚本，外部网络请求仍有可能。依赖同源存储、跨文档脚本或模块加载的页面可能受限。

## 开机常驻

在 Linux 上以文档所属用户执行。示例服务使用默认目录和回环地址，按需修改 ExecStart。

```sh
install -Dm755 folio-live ~/.local/bin/folio-live
install -Dm644 folio-live.service ~/.config/systemd/user/folio-live.service
systemctl --user daemon-reload
systemctl --user enable --now folio-live
systemctl --user status folio-live
```

如需在注销后继续运行，请由管理员按当地策略为该用户启用 linger。查看日志用 journalctl --user -u folio-live，停止用 systemctl --user disable --now folio-live。

## Agent 配套技能

运行 `./folio-live skill install` 即可独立安装 [html-report](skills/html-report/SKILL.md)。Claude Code 的 ~/.claude/skills/html-report 与 Codex 的 ~/.agents/skills/html-report 链接到 ~/.local/share/folio-live/skills 下同一个版本。默认在 ~/.claude/CLAUDE.md 和 ~/.codex/AGENTS.md 追加一次使用指引。自动选择技能取决于 Agent 对需求的判断。

同名技能、旧版 ~/.codex/skills/html-report、手改过的受管技能及已有手动服务均会保留并提示冲突。请对比并备份后自行迁移。手动安装服务与一键安装二选一。

```sh
skill="$HOME/.agents/skills/html-report"
python3 "$skill/scripts/publish.py" "$skill/assets/example.html" demo live-preview
```

可以对 Agent 说「使用 $html-report 给我写一篇带时序图的缓存失效分析，归档到 systems/cache-invalidation」。发布脚本依赖 Python 3，支持原子替换和基于旧 SHA-256 的冲突检查。服务本身不需要 Python。

## 更新与性能

- Linux 在目录树上监听写完关闭、移入、移出及删除，按路径做尾沿防抖，默认 60 ms，配置范围 30–100 ms。相同内容跳过通知。防抖时间不等于浏览器实际延迟。
- 入口变化后解析正文并通过 SSE 发送变更。首页重新拉取匹配列表，阅读页只重载对应文章。优先恢复原章节偏移，缺少锚点时使用滚动高度。独立打开的原始页面不主动刷新。
- 启动全量扫描。索引驻内存，查询使用大小写不敏感的多词子串匹配，成本随正文总量增长。推荐本地文件系统。网络盘、事件队列溢出或目录被整体替换时可能漏掉事件，重启服务重新扫描。技能中的事件约定还包含后续设计目标。
- 开发验证用 go test -race ./...。Linux 为主要部署平台，其他平台采用通用文件监听事件。

### 性能报告模板

使用 [html-report 技能包](skills/html-report/SKILL.md) 的 [实验数据格式](skills/html-report/references/performance.md) 可以从同一份输入生成可离线阅读的版本对比和优化记录。脚本仅依赖 Python 3 标准库。以下示例使用虚构数据。

```sh
skill=skills/html-report
python3 "$skill/scripts/performance.py" "$skill/assets/experiment.json" compare compare.html
python3 "$skill/scripts/performance.py" "$skill/assets/experiment.json" log log.html
```

要新增报告类型，参阅[领域模板扩展方法](skills/html-report/references/profiles.md)。
