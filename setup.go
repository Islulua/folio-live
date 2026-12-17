package main

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

//go:embed skills/html-report/*.md skills/html-report/agents/*.yaml skills/html-report/assets/* skills/html-report/profiles/*/*.md skills/html-report/profiles/*/*.html skills/html-report/references/*.md skills/html-report/scripts/*.py folio-live.service
var distribution embed.FS

func defaultDocs() string {
	if v := os.Getenv("HTML_DOCS_ROOT"); v != "" {
		return v
	}
	h, _ := os.UserHomeDir()
	b, _ := os.ReadFile(filepath.Join(h, ".config/folio-live/root"))
	return strings.TrimSuffix(string(b), "\n")
}

func treeID(tree fs.FS) (string, error) {
	hash := sha256.New()
	err := fs.WalkDir(tree, ".", func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			if d.Name() == "__pycache__" {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("unexpected file %s", p)
		}
		b, e := fs.ReadFile(tree, p)
		if e == nil {
			fmt.Fprintf(hash, "%q %x\n", p, sha256.Sum256(b))
		}
		return e
	})
	return fmt.Sprintf("%x", hash.Sum(nil)), err
}

func replaceFile(p string, b []byte, mode fs.FileMode) error {
	dir := filepath.Dir(p)
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(dir, ".folio-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	if err := f.Close(); e == nil {
		e = err
	}
	if e != nil {
		return e
	}
	if e = os.Chmod(f.Name(), mode); e != nil {
		return e
	}
	return os.Rename(f.Name(), p)
}

func installTree(src fs.FS, dest string) error {
	if _, e := os.Lstat(dest); e == nil {
		return checkTree(dest)
	} else if !os.IsNotExist(e) {
		return e
	}
	parent := filepath.Dir(dest)
	if e := os.MkdirAll(parent, 0700); e != nil {
		return e
	}
	tmp, e := os.MkdirTemp(parent, ".install-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(tmp)
	e = fs.WalkDir(src, ".", func(p string, d fs.DirEntry, e error) error {
		if e != nil || d.IsDir() {
			return e
		}
		b, e := fs.ReadFile(src, p)
		if e != nil {
			return e
		}
		return replaceFile(filepath.Join(tmp, p), b, 0600)
	})
	if e != nil {
		return e
	}
	return os.Rename(tmp, dest)
}
func checkTree(dir string) error {
	info, e := os.Lstat(dir)
	if e != nil {
		return e
	}
	if !info.IsDir() {
		return fmt.Errorf("invalid skill directory %s", dir)
	}
	id, e := treeID(os.DirFS(dir))
	if e != nil {
		return e
	}
	if id != filepath.Base(dir) {
		return fmt.Errorf("modified skill preserved at %s", dir)
	}
	return nil
}

const guidance = "<!-- folio-live:begin -->\n生成 HTML 技术报告、Kernel 性能对比、优化记录或向 Folio 文档库发布时，请使用 html-report 技能。遵循用户指定的输出位置和提交要求。发布到文档库时使用配套 scripts/publish.py，遵循本地 Git 设置，不自动推送。\n<!-- folio-live:end -->"

func addGuide(path string) error {
	info, e := os.Lstat(path)
	if os.IsNotExist(e) {
		return replaceFile(path, []byte(guidance+"\n"), 0600)
	}
	if e != nil {
		return e
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("preserved %s", path)
	}
	old, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	if bytes.Contains(old, []byte(guidance)) {
		return nil
	}
	if bytes.Contains(old, []byte("<!-- folio-live:")) {
		return fmt.Errorf("custom instructions preserved at %s", path)
	}
	return replaceFile(path, append(old, []byte("\n\n"+guidance+"\n")...), info.Mode().Perm())
}

func linkAgent(link, target string, apply bool) error {
	old, e := os.Readlink(link)
	if e == nil {
		if filepath.Dir(old) != filepath.Dir(target) {
			return fmt.Errorf("unmanaged link preserved %s", link)
		}
		if e = checkTree(old); e != nil {
			return e
		}
		if old == target {
			return nil
		}
	} else if !os.IsNotExist(e) {
		return fmt.Errorf("existing skill preserved %s", link)
	}
	if !apply {
		return fmt.Errorf("missing or outdated %s", link)
	}
	dir := filepath.Dir(link)
	if e = os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	if old == "" {
		return os.Symlink(target, link)
	}
	tmp, e := os.MkdirTemp(dir, ".link-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(tmp)
	p := filepath.Join(tmp, "html-report")
	if e = os.Symlink(target, p); e != nil {
		return e
	}
	return os.Rename(p, link)
}

func setupGit(root string) error {
	if _, e := exec.LookPath("git"); e != nil {
		return e
	}
	if _, e := os.Lstat(filepath.Join(root, ".git")); os.IsNotExist(e) {
		if exec.Command("git", "-C", root, "rev-parse", "--git-dir").Run() == nil {
			return fmt.Errorf("inside another repository, use --git=false")
		}
		if e = exec.Command("git", "-C", root, "init", "-q").Run(); e != nil {
			return e
		}
	}
	top, e := exec.Command("git", "-C", root, "rev-parse", "--show-toplevel").Output()
	real, _ := filepath.EvalSymlinks(root)
	if e != nil || strings.TrimSuffix(string(top), "\n") != real {
		return fmt.Errorf("unexpected Git root")
	}
	return exec.Command("git", "-C", root, "config", "--local", "folio.autocommit", "true").Run()
}

func userService(home, root string, port int) error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("systemd requires Linux")
	}
	if strings.ContainsAny(root, "$%\\\"") {
		return fmt.Errorf("unsupported systemd path %q", root)
	}
	bin := filepath.Join(home, ".local/share/folio-live/bin/folio-live")
	unit := filepath.Join(home, ".config/systemd/user/folio-live.service")
	src, e := os.Executable()
	if e != nil {
		return e
	}
	b, e := os.ReadFile(src)
	if e != nil {
		return e
	}
	tpl, _ := distribution.ReadFile("folio-live.service")
	line := fmt.Sprintf(`ExecStart=%%h/.local/share/folio-live/bin/folio-live -root "%s" -listen 127.0.0.1:%d`, root, port)
	data := []byte(strings.Replace(string(tpl), "ExecStart=%h/.local/bin/folio-live -root %h/html-docs -listen 127.0.0.1:8080", line, 1))
	stamp := bin + ".sha256"
	digest := func(x, y []byte) string { return fmt.Sprintf("%x %x", sha256.Sum256(x), sha256.Sum256(y)) }
	old, be := os.ReadFile(bin)
	prev, ue := os.ReadFile(unit)
	if !os.IsNotExist(be) || !os.IsNotExist(ue) {
		stored, e := os.ReadFile(stamp)
		if e != nil || be != nil || ue != nil || string(stored) != digest(old, prev) {
			return fmt.Errorf("unmanaged or modified service preserved, check %s and %s", bin, unit)
		}
	}
	changed := !bytes.Equal(old, b) || !bytes.Equal(prev, data)
	if changed {
		if e = replaceFile(bin, b, 0700); e != nil {
			return e
		}
		if e = replaceFile(unit, data, 0600); e != nil {
			return e
		}
		if e = replaceFile(stamp, []byte(digest(b, data)), 0600); e != nil {
			return e
		}
	}
	commands := [][]string{{"--user", "daemon-reload"}, {"--user", "enable", "folio-live.service"}, {"--user", "start", "folio-live.service"}}
	if changed {
		commands[2][1] = "restart"
	}
	for _, args := range commands {
		if out, e := exec.Command("systemctl", args...).CombinedOutput(); e != nil {
			return fmt.Errorf("systemctl %v: %w %s", args, e, out)
		}
	}
	return nil
}

func setup(args []string) error {
	home, e := os.UserHomeDir()
	if e != nil {
		return e
	}
	usage := "folio-live init | skill install | skill update | skill status | doctor"
	cmd := args[0]
	args = args[1:]
	if cmd == "skill" && len(args) > 0 {
		cmd = "skill " + args[0]
		args = args[1:]
	}
	switch cmd {
	case "init", "skill install", "skill update", "skill status", "doctor":
	default:
		return fmt.Errorf("usage: %s", usage)
	}
	initMode := cmd == "init"
	check := cmd == "doctor" || cmd == "skill status"
	flags := flag.NewFlagSet(cmd, flag.ContinueOnError)
	agents := flags.String("agents", "claude,codex", "claude,codex or none")
	guide := flags.Bool("instructions", true, "include global agent instructions")
	var yes, dry, git, service bool
	port := 8080
	root := defaultDocs()
	if root == "" {
		root = filepath.Join(home, "html-docs")
	}
	if !check {
		flags.BoolVar(&dry, "dry-run", false, "show plan only")
		flags.BoolVar(&yes, "yes", false, "apply without prompting")
	}
	if initMode {
		flags.StringVar(&root, "root", root, "document library")
		flags.IntVar(&port, "port", 8080, "loopback service port")
		flags.BoolVar(&git, "git", true, "initialize Git and enable local publishing commits")
		flags.BoolVar(&service, "service", runtime.GOOS == "linux", "enable systemd user service")
	}
	if e = flags.Parse(args); e == flag.ErrHelp {
		return nil
	} else if e != nil {
		return e
	}
	if flags.NArg() != 0 || root == "" || strings.ContainsAny(root, "\r\n") || port < 1 || port > 65535 {
		return fmt.Errorf("invalid arguments")
	}
	root, e = filepath.Abs(root)
	if e != nil {
		return e
	}
	codex := os.Getenv("CODEX_HOME")
	if codex == "" {
		codex = filepath.Join(home, ".codex")
	}
	claude := os.Getenv("CLAUDE_CONFIG_DIR")
	if claude == "" {
		claude = filepath.Join(home, ".claude")
	}
	type integration struct{ link, instructions string }
	var selected []integration
	for _, name := range strings.Split(*agents, ",") {
		switch name {
		case "claude":
			selected = append(selected, integration{filepath.Join(claude, "skills/html-report"), filepath.Join(claude, "CLAUDE.md")})
		case "codex":
			selected = append(selected, integration{filepath.Join(home, ".agents/skills/html-report"), filepath.Join(codex, "AGENTS.md")})
		case "none":
			if *agents == "none" {
				continue
			}
			fallthrough
		default:
			return fmt.Errorf("invalid agent %q", name)
		}
	}
	src, _ := fs.Sub(distribution, "skills/html-report")
	id, e := treeID(src)
	if e != nil {
		return e
	}
	dest := filepath.Join(home, ".local/share/folio-live/skills", id)
	fmt.Printf("Folio Live · %s · html-report %.12s\n", cmd, id)
	if initMode {
		fmt.Printf("文档库 %s · Git 本地自动提交 %t · systemd %t · http://127.0.0.1:%d\n", root, git, service, port)
	}
	for _, a := range selected {
		fmt.Println("技能", a.link)
		if *guide {
			fmt.Println("全局指引", a.instructions)
		}
	}
	if dry {
		return nil
	}
	if !check && !yes {
		fmt.Print("确认执行？[y/N] ")
		var s string
		fmt.Scanln(&s)
		if !strings.EqualFold(s, "y") && !strings.EqualFold(s, "yes") {
			fmt.Println("取消")
			return nil
		}
	}
	failed := false
	report := func(label string, err error) {
		if err != nil {
			failed = true
			fmt.Println("✗", label, err)
		} else {
			fmt.Println("✓", label)
		}
	}
	if initMode {
		if e = os.MkdirAll(root, 0700); e != nil {
			return e
		}
		if e = replaceFile(filepath.Join(home, ".config/folio-live/root"), []byte(root+"\n"), 0600); e != nil {
			return e
		}
		if git {
			report("Git", setupGit(root))
		}
		if v := os.Getenv("HTML_DOCS_ROOT"); v != "" && v != root {
			fmt.Println("注意 HTML_DOCS_ROOT 优先于保存的文档目录")
		}
	}
	if len(selected) > 0 && !check {
		if e = installTree(src, dest); e != nil {
			return e
		}
	}
	for _, a := range selected {
		if a.instructions == filepath.Join(codex, "AGENTS.md") {
			legacy := filepath.Join(codex, "skills/html-report")
			if _, err := os.Lstat(legacy); err == nil {
				report("Codex", fmt.Errorf("legacy skill preserved at %s, compare before migrating", legacy))
				continue
			}
		}
		e = linkAgent(a.link, dest, !check)
		report(a.link, e)
		if e == nil && *guide {
			if check {
				data, err := os.ReadFile(a.instructions)
				if err == nil && !bytes.Contains(data, []byte(guidance)) {
					err = fmt.Errorf("missing guidance")
				}
				report(a.instructions, err)
			} else {
				report(a.instructions, addGuide(a.instructions))
			}
		}
	}
	if service {
		report("systemd", userService(home, root, port))
	}
	if cmd == "doctor" || initMode {
		_, e = exec.LookPath("python3")
		report("python3", e)
		if _, err := os.Stat(filepath.Join(root, ".git")); err == nil {
			v, _ := exec.Command("git", "-C", root, "config", "--local", "--bool", "folio.autocommit").Output()
			if string(v) == "true\n" {
				report("Git author", exec.Command("git", "-C", root, "var", "GIT_AUTHOR_IDENT").Run())
			} else {
				fmt.Println("Git 自动提交未开启")
			}
		}
		if cmd == "doctor" {
			info, err := os.Stat(root)
			if err == nil && !info.IsDir() {
				err = fmt.Errorf("not a directory")
			}
			report(root, err)
			if _, err = os.Stat(filepath.Join(home, ".config/systemd/user/folio-live.service")); err == nil {
				report("systemd", exec.Command("systemctl", "--user", "is-active", "--quiet", "folio-live.service").Run())
			} else {
				fmt.Println("未配置 systemd 用户服务")
			}
		}
	}
	if failed {
		return fmt.Errorf("部分项目未完成，请检查上方提示")
	}
	return nil
}
