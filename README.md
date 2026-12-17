# Folio Live

在 Linux 上写 HTML，在浏览器里读。把报告放入一个目录，Folio 就会收录标题、摘要与正文。按更新时间浏览、按目录过滤、输入多个词搜索，阅读时跟随文档更新。无需前端构建、外部字体、数据库或内容发布 API。

## 启动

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

每个 .html 或 .htm 都是独立文章。首层目录作为分类，隐藏路径和 assets 子树不收录。推荐 UTF-8、title、meta description 和带稳定 id 的标题。优先相对路径。将图片等资源先写好，再发布引用它们的文章。资源单独变化时请手动刷新。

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

将 [html-report](skills/html-report/SKILL.md) 复制到 Agent 的技能目录。已有同名技能时先比较内容。以 Codex 为例：

```sh
mkdir -p ~/.codex/skills
test -e ~/.codex/skills/html-report || cp -R skills/html-report ~/.codex/skills/
python3 skills/html-report/scripts/publish.py skills/html-report/assets/example.html demo live-preview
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
