package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestSettingsValidationAndPersist(t *testing.T) {
	t.Chdir(t.TempDir())
	a := isolatedApp(t)
	a.reload = make(chan struct{}, 1)
	cfg, err := readConfig()
	if err != nil || len(cfg.Roots) > 0 || !strings.HasSuffix(cfg.From, "-01-01") || cfg.ReportLength != "standard" {
		t.Fatal(cfg, err)
	}
	cfg.Roots = []string{"~/work", "~/work"}
	cfg.Emails = []string{"Dev@Example.org", " dev@example.org "}
	cfg.ReportLength = "short"
	cfg.Aliases = map[string]string{"repo": "测试工程"}
	cfg.Minutes = 7
	cfg.Appearance = "dark"
	cfg.DisableGit = true
	cfg.DisableCodex = true
	stored, err := a.saveSettings(cfg)
	if err != nil || len(stored.Roots) != 1 || len(stored.Emails) != 1 || stored.Emails[0] != "dev@example.org" {
		t.Fatal(stored, err)
	}
	if len(a.reload) != 1 {
		t.Fatal("settings must trigger a rescan")
	}
	loaded, err := readConfig()
	if err != nil || !reflect.DeepEqual(stored, loaded) {
		t.Fatal(loaded, err)
	}
	for _, invalidInput := range []func(*Config){
		func(c *Config) { c.Minutes = 0 }, func(c *Config) { c.Minutes = 1441 },
		func(c *Config) { c.Roots = []string{"relative-path"} }, func(c *Config) { c.Roots = []string{"~/"} },
		func(c *Config) { c.Emails = []string{"wrong"} }, func(c *Config) { c.From = "2025-02-29" },
		func(c *Config) { c.Appearance = "red" }, func(c *Config) { c.ReportLength = "tiny" },
	} {
		broken := stored
		invalidInput(&broken)
		if _, err := a.saveSettings(broken); !errors.Is(err, invalid) {
			t.Errorf("accepted %+v", broken)
		}
	}
	if after, _ := readConfig(); !reflect.DeepEqual(after, stored) {
		t.Fatal("invalid update changed configuration")
	}
	state, err := a.syncNow(true)
	if err != nil || state.Repos != 0 || state.Sessions != 0 || state.Storage != "sqlite" {
		t.Fatal(state, err)
	}
}
func TestSettingsRejectCrossOrigin(t *testing.T) {
	t.Chdir(t.TempDir())
	app := isolatedApp(t)
	cfg := defaultConfig()
	cfg.Appearance = "dark"
	b, _ := json.Marshal(cfg)
	for _, origin := range []string{"https://example.com", "http://" + host} {
		r := httptest.NewRequest("POST", "http://"+host+"/api/settings", bytes.NewReader(b))
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Shiri", "1")
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		app.handler().ServeHTTP(w, r)
		if strings.HasPrefix(origin, "https") {
			if w.Code != 403 || app.config().Appearance == "dark" {
				t.Fatal("unexpected settings change")
			}
		} else if w.Code != 200 || app.config().Appearance != "dark" {
			t.Fatal(w.Code, w.Body)
		}
	}
}
func TestBackupAndRestart(t *testing.T) {
	t.Chdir(t.TempDir())
	ctx := context.Background()
	db, err := openDB(ctx, databaseName)
	if err != nil {
		t.Fatal(err)
	}
	a := &App{db: db, cfg: defaultConfig()}
	const day = "2025-02-03"
	for i := 0; i < 12; i++ {
		if err := a.mutate(ctx, "entry", Mutation{Day: day, Project: "样例项目", Subject: fmt.Sprintf("核对工作项 %d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	first, _ := a.searchPage(ctx, "核对", "1")
	second, _ := a.searchPage(ctx, "核对", "2")
	if len(first) != 10 || len(second) != 2 || first[9].ID == second[0].ID {
		t.Fatal("分页不正确")
	}
	if err := a.mutate(ctx, "save", Mutation{Day: day, Kind: "week", Body: "留存快照"}); err != nil {
		t.Fatal(err)
	}
	file, err := a.backup(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(file); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{databaseName, file} {
		check, err := openDB(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		var history string
		if err = check.QueryRow("select body from report where id=1").Scan(&history); err != nil || history != "留存快照" {
			t.Fatal(err, history)
		}
		b := &App{db: check, cfg: defaultConfig()}
		load, err := b.data(ctx, "week", day, false)
		if err != nil || load["report"].(Report).Count != 12 || load["calendar"].(map[string]int)[day] != 12 {
			t.Fatal(err, load)
		}
		check.Close()
	}
	ro, err := sql.Open("sqlite", "file:"+databaseName+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer ro.Close()
	a.db = ro
	material, err := a.data(ctx, "week", day, true)
	if err != nil || len(material["items"].([]Item)) != 12 || material["calendar"] != nil {
		t.Fatal(err, material)
	}
}
func TestAutomaticDraftOnRuleUpgrade(t *testing.T) {
	a := isolatedApp(t)
	ctx := context.Background()
	day := "2025-01-06"
	if err := a.mutate(ctx, "entry", Mutation{Day: day, Project: "核对", Subject: "检查迁移后的资料。"}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.Exec("update day_sheet set draft='旧版半句…'"); err != nil {
		t.Fatal(err)
	}
	data, err := a.data(ctx, "week", day, false)
	if err != nil {
		t.Fatal(err)
	}
	daily := data["day"].(Day)
	if strings.Contains(daily.Draft, "…") || !strings.Contains(daily.Draft, "检查迁移后的资料") {
		t.Fatal(daily)
	}
	if err = a.mutate(ctx, "brief", Mutation{Day: day, Version: daily.Version, Body: "仍需确认后续安排。"}); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"short", "standard", "long"} {
		data, err = a.reportData(ctx, "week", day, true, mode)
		if err != nil || !strings.Contains(data["report"].(Report).Body, "仍需确认后续安排") {
			t.Fatal(mode, err, data)
		}
	}
	if _, err = a.reportData(ctx, "week", day, false, "invalid"); !errors.Is(err, invalid) {
		t.Fatal(err)
	}
	if err = a.mutate(ctx, "entry", Mutation{Day: day, ID: 1, Project: "核对", Subject: "检查迁移后的资料。", Included: false}); err != nil {
		t.Fatal(err)
	}
	out, err := a.data(ctx, "week", day, true)
	raw, _ := json.Marshal(out)
	if err != nil || bytes.Contains(raw, []byte("仍需确认")) || bytes.Contains(raw, []byte("检查迁移")) {
		t.Fatal(err, out)
	}
}
func TestBackupDuringWrite(t *testing.T) {
	t.Chdir(t.TempDir())
	a := isolatedApp(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { _, e := a.backup(ctx); done <- e }()
	if err := a.mutate(ctx, "save", Mutation{Day: "2025-06-02", Kind: "week", Body: "校订"}); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
