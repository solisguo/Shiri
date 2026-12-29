package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Appearance    string            `json:"appearance"`
	ReportLength  string            `json:"report_length"`
	DisableGit    bool              `json:"disable_git"`
	DisableCodex  bool              `json:"disable_codex"`
	PreferredPath string            `json:"preferred_path,omitempty"`
	Roots         []string          `json:"roots"`
	Emails        []string          `json:"extra_emails"`
	From          string            `json:"from"`
	Minutes       int               `json:"minutes"`
	Aliases       map[string]string `json:"projects"`
}
type Evidence struct {
	Repo  string   `json:"repo"`
	Ref   string   `json:"ref,omitempty"`
	Title string   `json:"title,omitempty"`
	Lines []string `json:"lines,omitempty"`
	Merge bool     `json:"merge,omitempty"`
}
type Item struct {
	Summary  string    `json:"summary,omitempty"`
	Mirror   int64     `json:"mirror,omitempty"`
	ID       int64     `json:"id"`
	Day      string    `json:"day"`
	Source   string    `json:"source"`
	Key      string    `json:"-"`
	Project  string    `json:"project"`
	Subject  string    `json:"subject"`
	Original string    `json:"original"`
	At       time.Time `json:"at"`
	Included bool      `json:"included"`
	Evidence Evidence  `json:"evidence"`
}
type State struct {
	Storage  string    `json:"storage"`
	Time     time.Time `json:"time"`
	Repos    int       `json:"repos"`
	Sessions int       `json:"sessions"`
	Changed  int       `json:"changed"`
	Warnings []string  `json:"warnings"`
	Roots    []string  `json:"roots"`
	Minutes  int       `json:"minutes"`
	From     string    `json:"from"`
}

var (
	space     = regexp.MustCompile(`\s+`)
	secrets   = regexp.MustCompile(`(?i)(?:-----BEGIN [A-Z ]*PRIVATE KEY|(?:sk-|ghp_|github_pat_|glpat-|xox[baprs]-)[a-z0-9_-]{10,}|(?:bearer|password|passwd|access[_-]?token|secret|api[_-]?key|密钥|密码|口令)\s*["']?\s*[:=： ]\s*["']?\S+|[a-z]+://[^/\s:]+:[^/\s@]+@)`)
	addresses = regexp.MustCompile(`(?:https?://|/Users/|/private/|/home/|/var/|~/|[a-zA-Z]:[\\/])[^\s，。；、）<>]+|[\w.+-]+@[\w.-]+\.\w+|\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	markdown  = regexp.MustCompile(`!?\[([^]\n]*)\]\([^\n)]*\)`)
	skip      = regexp.MustCompile(`^(?:第\s*\d+\s*题(?:已确认|按|确认|选择|调整|修正)?[，,、：:。 ]*|已确认信息[，,、：:。 ]*|[-*#> ]+|\d+[.)、]\s*)`)
	prefix    = regexp.MustCompile(`(?i)^(?:feat|fix|refactor|docs?|chore|build|style|test|ci|perf|release|update|merge|revert)(?:\([^)]*\))?!?\s*[:：]\s*`)
)

func tidy(s string) string {
	return strings.TrimSpace(space.ReplaceAllString(strings.ToValidUTF8(strings.ReplaceAll(s, "\x00", ""), ""), " "))
}
func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n < 2 {
		return ""
	}
	return string(r[:n-1]) + "…"
}
func clean(s string) string {
	if secrets.MatchString(s) {
		return "含敏感字段，已隐藏"
	}
	s = markdown.ReplaceAllString(s, "$1")
	s = addresses.ReplaceAllString(s, "[已隐去]")
	return tidy(strings.NewReplacer("**", "", "`", "", "__", "", "<oai-mem-citation>", "").Replace(s))
}

// 只保留公开答复的结果句，不采集提示、工具调用、代码块或追问选项。
func excerpt(s string) string {
	parts := []string{}
	code := false
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "```") {
			code = !code
			continue
		}
		if code || l == "" || strings.HasPrefix(l, "|") || strings.HasPrefix(l, "<") || strings.HasPrefix(l, "---") {
			continue
		}
		if strings.HasPrefix(l, "#") && (strings.Contains(l, "问题 ") || strings.Contains(l, "待确认")) {
			break
		}
		l = clean(l)
		for i := 0; i < 3; i++ {
			l = skip.ReplaceAllString(l, "")
		}
		if len([]rune(l)) < 7 || strings.ContainsAny(l, "?？") || strings.Contains(l, "已隐去") || strings.Contains(l, "已隐藏") || strings.HasPrefix(l, "请") || strings.HasPrefix(l, "建议") || strings.HasPrefix(l, "问题 ") {
			continue
		}
		l = strings.Trim(l, "，。 ：:")
		if l == "" || strings.HasPrefix(l, "查看") || strings.Contains(l, "如下") || strings.Contains(l, "示例") || strings.Contains(l, "下一题") || strings.HasPrefix(l, "具体看") || strings.Contains(l, "哪一天") {
			continue
		}
		parts = append(parts, l)
		if len([]rune(strings.Join(parts, "。"))) >= 64 || len(parts) == 3 {
			break
		}
	}
	return clip(strings.Join(parts, "。"), 180)
}
func (c Config) project(repo string) string {
	if a := c.Aliases[repo]; a != "" {
		return a
	}
	return repo
}
func (c Config) allowed(dir string) bool {
	if !filepath.IsAbs(dir) {
		return false
	}
	dir = filepath.Clean(dir)
	for _, root := range c.Roots {
		if rel, err := filepath.Rel(root, dir); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return true
		}
	}
	return false
}
func git(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"--no-pager", "--no-lazy-fetch", "-C", dir}, args...)...)
	hideConsole(cmd)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	b, err := cmd.Output()
	return strings.TrimSpace(string(b)), err
}
func (c Config) commits(dir string) ([]Item, error) {
	addr, _ := git(dir, "config", "user.email")
	mine := map[string]bool{}
	for _, s := range append([]string{addr}, c.Emails...) {
		if s = tidy(s); s != "" {
			mine[strings.ToLower(s)] = true
		}
	}
	if len(mine) == 0 {
		return nil, fmt.Errorf("缺少作者邮箱")
	}
	// 按作者日期归档，并读取所有本地可见引用，避免只记录当前分支。
	log, err := git(dir, "log", "-z", "--all", "--format=%H%x1f%at%x1f%ae%x1f%P%x1f%s%x1f%b", "--no-show-signature", "--since-as-filter="+c.From+"T00:00:00+08:00")
	if err != nil {
		return nil, err
	}
	var out []Item
	repo := filepath.Base(dir)
	for _, line := range strings.Split(log, "\x00") {
		f := strings.SplitN(line, "\x1f", 6)
		if len(f) != 6 || !mine[strings.ToLower(f[2])] {
			continue
		}
		t, err := strconv.ParseInt(f[1], 10, 64)
		if err != nil {
			continue
		}
		at := time.Unix(t, 0).In(zone)
		day := at.Format(layout)
		if day < c.From || day > today() {
			continue
		}
		merge := len(strings.Fields(f[3])) > 1
		subject := clip(clean(prefix.ReplaceAllString(f[4], "")), 400)
		if subject == "" {
			subject = "无标题提交"
		}
		out = append(out, Item{Day: day, Source: "git", Key: dir + "#" + f[0], Project: c.project(repo), Subject: subject, At: at, Included: !merge, Evidence: Evidence{Repo: repo, Ref: f[0], Merge: merge, Lines: commitDetails(f[5])}})
	}
	return out, nil
}
func indexNames(root string) map[string]string {
	out := map[string]string{}
	f, err := os.Open(filepath.Join(root, "session_index.jsonl"))
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var p struct {
			ID   string
			Name string `json:"thread_name"`
		}
		if json.Unmarshal(sc.Bytes(), &p) == nil && p.Name != "" {
			out[p.ID] = clip(clean(p.Name), 100)
		}
	}
	return out
}

type sessionMeta struct {
	ID, Cwd      string
	Source       json.RawMessage
	ThreadSource string `json:"thread_source"`
}
type event struct {
	Timestamp time.Time
	Type      string
	Payload   struct {
		Type, Role, Phase string
		Turn              string `json:"turn_id"`
		Last              string `json:"last_agent_message"`
		Content           []struct{ Text string }
	}
}

func readMeta(line []byte) (sessionMeta, bool) {
	var h struct {
		Type    string
		Payload sessionMeta
	}
	if json.Unmarshal(line, &h) != nil || h.Type != "session_meta" || h.Payload.ID == "" {
		return sessionMeta{}, false
	}
	p := h.Payload
	if bytes.Contains(p.Source, []byte("subagent")) || p.ThreadSource == "subagent" {
		return sessionMeta{}, false
	}
	return p, true
}
func (c Config) session(file string, names map[string]string) ([]Item, bool, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	rd := bufio.NewReaderSize(f, 128*1024)
	header, err := rd.ReadBytes('\n')
	if err != nil {
		return nil, false, err
	}
	meta, ok := readMeta(header)
	if !ok || !c.allowed(meta.Cwd) {
		return nil, false, nil
	}
	repo := filepath.Base(meta.Cwd)
	title := names[meta.ID]
	byDay := map[string]*Item{}
	seen := map[string]bool{}
	var last string
	broken := 0
	for {
		l, e := rd.ReadBytes('\n')
		if e != nil {
			if e == io.EOF {
				break
			}
			return nil, true, e
		}
		if !bytes.Contains(l, []byte(`"task_complete"`)) && !bytes.Contains(l, []byte(`"task_started"`)) && !bytes.Contains(l, []byte(`"final_answer"`)) {
			continue
		}
		var v event
		if json.Unmarshal(l, &v) != nil {
			if !json.Valid(l) {
				broken++
			}
			continue
		}
		p := v.Payload
		if v.Type == "response_item" && p.Role == "assistant" && p.Phase == "final_answer" {
			var ar []string
			for _, x := range p.Content {
				ar = append(ar, x.Text)
			}
			last = strings.Join(ar, "\n")
			continue
		}
		if v.Type != "event_msg" {
			continue
		}
		if p.Type == "task_started" {
			last = ""
			continue
		}
		if p.Type != "task_complete" {
			continue
		}
		answer := p.Last
		if answer == "" {
			answer = last
		}
		last = ""
		if answer == "" || v.Timestamp.IsZero() {
			continue
		}
		if p.Turn != "" && seen[p.Turn] {
			continue
		}
		seen[p.Turn] = true
		at := v.Timestamp.In(zone)
		day := at.Format(layout)
		if day < c.From || day > today() {
			continue
		}
		line := excerpt(answer)
		if line == "" {
			line = "本轮已结束，未提取到适合汇报的语句"
		}
		item := byDay[day]
		if item == nil {
			item = &Item{Day: day, Source: "codex", Key: meta.ID + "#" + day, Project: c.project(repo), Included: true, Evidence: Evidence{Repo: repo, Ref: meta.ID, Title: title}}
			byDay[day] = item
		}
		item.At = at
		item.Evidence.Lines = append(item.Evidence.Lines, at.Format("15:04")+"  "+line)
	}
	var out []Item
	for _, item := range byDay {
		label := title
		if label == "" {
			label = "工作会话"
		}
		result := bestExcerpt(item.Evidence.Lines)
		item.Subject = label
		if result != "" && !strings.Contains(result, label) {
			item.Subject += "。" + result
		} else if result != "" {
			item.Subject = result
		}
		out = append(out, *item)
	}
	if broken > 0 {
		return nil, true, fmt.Errorf("有 %d 行损坏，保留上次记录", broken)
	}
	return out, true, nil
}
func bestExcerpt(lines []string) string {
	best := ""
	score := -1
	for _, entry := range lines {
		l := strings.TrimSpace(entry[5:])
		if strings.HasPrefix(l, "本轮已结束") || strings.HasPrefix(l, "我会") || strings.Contains(l, "第 1 题已发出") {
			continue
		}
		s := 0
		for _, word := range []string{"完成", "已更新", "已确认", "已修正", "已推送", "验证通过", "已提交", "已调整", "接口", "已核验", "排查", "修复", "优化", "统计"} {
			if strings.Contains(l, word) {
				s += 2
			}
		}
		if strings.Contains(l, "已发出") || strings.Contains(l, "待确认") {
			s -= 3
		}
		if s >= score {
			score = s
			best = l
		}
	}
	return clip(best, 120)
}
func (a *App) scan(force bool) (State, []Item, map[string]string) {
	cfg := a.config()
	state := State{Storage: "sqlite", Time: time.Now().In(zone), From: cfg.From, Minutes: cfg.Minutes, Roots: cfg.Roots, Warnings: []string{}}
	addWarning := func(s string) { state.Warnings = append(state.Warnings, s) }
	files := map[string]string{}
	var items []Item
	for _, root := range cfg.Roots {
		if cfg.DisableGit {
			break
		}
		filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				addWarning(filepath.Base(path) + " 无法访问")
				return nil
			}
			if !d.IsDir() {
				return nil
			}
			if path != root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules" || d.Name() == "target" || d.Name() == "dist" || d.Name() == "vendor") {
				return filepath.SkipDir
			}
			if _, err := os.Stat(filepath.Join(path, ".git")); err != nil {
				return nil
			}
			state.Repos++
			refs, err := git(path, "for-each-ref", "--format=%(objectname)")
			stamp := refs + today()
			if !force && err == nil && a.cache[path] == stamp {
				files[path] = stamp
				return filepath.SkipDir
			}
			batch, err := cfg.commits(path)
			if err != nil {
				addWarning(d.Name() + " 读取提交失败")
				return filepath.SkipDir
			}
			files[path] = stamp
			items = append(items, batch...)
			return filepath.SkipDir
		})
	}
	if cfg.DisableCodex || len(cfg.Roots) == 0 {
		return state, items, files
	}
	home, _ := os.UserHomeDir()
	base := filepath.Join(home, ".codex")
	names := indexNames(base)
	for _, folder := range []string{"sessions", "archived_sessions"} {
		dir := filepath.Join(base, folder)
		filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				if folder != "archived_sessions" || !os.IsNotExist(err) {
					addWarning(folder + " 访问失败")
				}
				return nil
			}
			if !d.Type().IsRegular() || !strings.HasSuffix(path, ".jsonl") {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				addWarning("会话文件不可读")
				return nil
			}
			key := strings.TrimSuffix(d.Name(), ".jsonl")
			if len(key) >= 36 {
				key = key[len(key)-36:]
			}
			stamp := fmt.Sprint(info.ModTime().UnixNano(), ":", info.Size(), names[key], today())
			if !force && a.cache[path] == stamp {
				state.Sessions++
				files[path] = stamp
				return nil
			}
			batch, ok, err := cfg.session(path, names)
			if err != nil {
				addWarning("会话 " + clip(key, 10) + " 读取失败")
				return nil
			}
			if ok {
				state.Sessions++
				files[path] = stamp
				items = append(items, batch...)
			}
			return nil
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Key < items[j].Key })
	return state, items, files
}
