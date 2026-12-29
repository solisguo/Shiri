package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPeriods(t *testing.T) {
	for _, tt := range [][4]string{
		{"week", "2027-01-03", "2026-12-28", "2027-01-03"},
		{"week", "2026-12-21", "2026-12-21", "2026-12-27"},
		{"month", "2024-02-14", "2024-02-01", "2024-02-29"},
		{"quarter", "2026-04-01", "2026-04-01", "2026-06-30"},
		{"year", "2026-12-31", "2026-01-01", "2026-12-31"},
	} {
		a, b, e := bounds(tt[0], tt[1])
		if e != nil || a.Format(layout) != tt[2] || b.Format(layout) != tt[3] {
			t.Fatal(tt, a, b, e)
		}
	}
	if _, _, e := bounds("year", "2026-02-29"); e == nil {
		t.Fatal("accepted bad date")
	}
}
func TestPublicResultsByShanghaiDay(t *testing.T) {
	dir := t.TempDir()
	lines := []string{
		`{"type":"session_meta","payload":{"cwd":"/work/repo","id":"t","source":"vscode"}}`,
		`{"type":"response_item","payload":{"role":"user","content":[{"text":"private"}]}}`,
		`{"type":"event_msg","timestamp":"2025-01-01T15:59:59Z","payload":{"type":"task_complete","turn_id":"a","last_agent_message":"完成第一轮设计。\npassword: sensitive\n/Users/person/document"}}`,
		`{"type":"event_msg","timestamp":"2025-01-01T16:00:00Z","payload":{"type":"task_complete","turn_id":"b","last_agent_message":"已通过回归测试。"}}`,
		`{"type":"event_msg","timestamp":"2025-01-01T16:01:00Z","payload":{"type":"task_complete","turn_id":"b","last_agent_message":"重复数据。"}}`,
		`{"type":"event_msg","timestamp":"2025-01-01T16:01:00Z","payload":{"type":"task_complete","turn_id":"c","last_agent_message":"已核对统计说明。"}}`,
	}
	path := filepath.Join(dir, "x.jsonl")
	if e := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"+`{"partial`), 0600); e != nil {
		t.Fatal(e)
	}
	cfg := Config{Roots: []string{"/work"}}
	list, ok, e := cfg.session(path, map[string]string{"t": "测试"})
	if e != nil || !ok || len(list) != 2 || cfg.allowed("/work2/repo") {
		t.Fatal(e, ok, list)
	}
	var count int
	for _, it := range list {
		count += len(it.Evidence.Lines)
		if it.Day == "2025-01-02" && len(it.Evidence.Lines) != 2 {
			t.Fatal(it)
		}
	}
	if count != 3 {
		t.Fatal(count)
	}
	body, _ := json.Marshal(list)
	for _, s := range []string{"sensitive", "private", "/Users", "重复数据"} {
		if strings.Contains(string(body), s) {
			t.Fatal(s)
		}
	}
	if _, yes := readMeta([]byte(`{"type":"session_meta","payload":{"cwd":"/work","id":"q","source":{"subagent":{}}}}`)); yes {
		t.Fatal("subagent")
	}
}
func TestNoCrossOrigin(t *testing.T) {
	h := (&App{}).handler()
	for _, u := range []string{"http://localhost:3334/api/sync", "http://127.0.0.1:3334/api/sync"} {
		req := httptest.NewRequest("POST", u, nil)
		req.Header.Set("Origin", "https://example.org")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != 403 {
			t.Fatal(w.Code)
		}
	}
}
func TestReportSources(t *testing.T) {
	from, to, _ := bounds("week", "2025-01-01")
	list := []Item{{Source: "manual", Day: "2025-01-01", Project: "工作台", Subject: "核对合并结果", Included: true}, {Day: "2025-01-02", Subject: "无效项", Source: "git"}}
	d := Day{Date: "2025-01-01", Draft: "新摘要", Edited: "人工摘要"}
	days := map[string]Day{d.Date: d}
	r := generate("week", from, to, list, days)
	if r.Count != 1 || r.Dates != 1 || len(r.Missing) != 4 || !strings.Contains(r.Body, d.Edited) || strings.Contains(r.Body, "无效项") {
		t.Fatal(r)
	}
	d.Stale = true
	days[d.Date] = d
	r = generate("week", from, to, list, days)
	if len(r.Stale) != 1 || strings.Contains(r.Body, d.Edited) || !strings.Contains(r.Body, d.Draft) {
		t.Fatal(r)
	}
}
func TestIsolatedSQLite(t *testing.T) {
	ctx := context.Background()
	testDB := isolatedApp(t).db
	var e error
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	root := filepath.Join(dir, "work")
	repo := filepath.Join(root, "repo")
	os.MkdirAll(repo, 0700)
	for _, k := range []string{"GIT_AUTHOR_DATE", "GIT_COMMITTER_DATE"} {
		t.Setenv(k, "2025-01-01T15:30:00+08:00")
	}
	run := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if b, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("%s %v", b, e)
		}
	}
	run("init", "-q")
	run("config", "user.email", "user@example.org")
	run("config", "user.name", "Test")
	run("commit", "--allow-empty", "-m", "fix: 测试第一条", "-m", "1. 修复列表中的重复记录;\n2. 完成三组测试，未部署;")
	run("commit", "--allow-empty", "--author=Other <other@example.org>", "-m", "不是本人")
	run("clone", "-q", repo, filepath.Join(root, "fork"))
	app := App{db: testDB, cfg: Config{Roots: []string{root}, From: "2025-01-01", Minutes: 15, Emails: []string{"user@example.org"}}}
	s, e := app.syncNow(true)
	if e != nil || s.Changed != 2 {
		t.Fatal(s, e)
	}
	s, e = app.syncNow(true)
	if e != nil || s.Changed != 0 {
		t.Fatal(s, e)
	}
	day := "2025-01-01"
	check := func(n int) Day {
		t.Helper()
		res, e := app.data(ctx, "week", day, false)
		if e != nil {
			t.Fatal(e)
		}
		if res["report"].(Report).Count != n {
			t.Fatal(res["report"])
		}
		return res["day"].(Day)
	}
	d := check(1)
	if !strings.Contains(d.Draft, "未部署") || !strings.Contains(d.Draft, "重复记录") {
		t.Fatal(d.Draft)
	}
	if e = app.mutate(ctx, "brief", Mutation{Day: day, Body: "自定义摘要", Version: d.Version}); e != nil {
		t.Fatal(e)
	}
	if check(1).body() != "自定义摘要" {
		t.Fatal("校订稿未生效")
	}
	if e = app.mutate(ctx, "entry", Mutation{Day: day, Project: "其他", Subject: "补充会议"}); e != nil {
		t.Fatal(e)
	}
	if !check(2).Stale {
		t.Fatal("未标记过期")
	}
	if e = app.mutate(ctx, "brief", Mutation{Day: day, Body: "旧版本", Version: d.Version}); e != conflict {
		t.Fatal(e)
	}
	list, e := items(ctx, testDB, day, day)
	if e != nil {
		t.Fatal(e)
	}
	for _, it := range list {
		if it.Source == "git" && it.Included {
			e = app.mutate(ctx, "entry", Mutation{ID: it.ID, Day: day, Project: "更正后的项目", Subject: "保留手改", Included: false})
			if e != nil {
				t.Fatal(e)
			}
		}
	}
	if _, e = app.syncNow(true); e != nil {
		t.Fatal(e)
	}
	check(1)
	for _, kind := range []string{"week", "month", "quarter", "year"} {
		res, e := app.data(ctx, kind, day, true)
		if e != nil {
			t.Fatal(e)
		}
		body := res["report"].(Report).Body
		if strings.Contains(body, "保留手改") || !strings.Contains(body, "补充会议") {
			t.Fatal(body)
		}
		if e = app.mutate(ctx, "save", Mutation{Kind: kind, Day: day, Body: body}); e != nil {
			t.Fatal(e)
		}
	}
	history, e := app.history(ctx, "")
	if e != nil || len(history.([]Archive)) != 4 {
		t.Fatal(history, e)
	}
	hits, e := app.search(ctx, "保留手改")
	if e != nil || len(hits) != 1 {
		t.Fatal(hits, e)
	}
	var n int
	if e = testDB.QueryRowContext(ctx, "select count(*) from report_material").Scan(&n); e != nil || n != 1 {
		t.Fatal(e, n)
	}
}
