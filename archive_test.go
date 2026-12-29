package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func isolatedApp(t *testing.T) *App {
	t.Helper()
	db, err := openDB(context.Background(), filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return &App{db: db, cfg: defaultConfig()}
}

func TestGroupedHistory(t *testing.T) {
	a := isolatedApp(t)
	ctx := context.Background()
	// 升级前已存了两份相同的报告，原始编号都要可查。
	if _, err := a.db.ExecContext(ctx, `insert into report(kind,period_start,period_end,body,created_at)
		values ('week','2024-12-30','2025-01-05','初稿'||char(13)||char(10)||'第一项','2025-01-01T12:00:00+08:00'),('week','2024-12-30','2025-01-05','初稿'||char(10)||'第一项','2025-01-01T15:00:00+08:00')`); err != nil {
		t.Fatal(err)
	}
	m := Mutation{Kind: "week", Day: "2025-01-02", Body: "  初稿\n第一项  "}
	res, err := a.saveReport(ctx, m)
	if err != nil || res.Created || res.ID != 2 {
		t.Fatal(res, err)
	}
	page, err := a.archivePage(ctx, "1")
	if err != nil || page.Total != 1 || page.Rows[0].VersionCount != 1 {
		t.Fatal(page, err)
	}
	m.Body = "修订稿"
	m.Day = "2024-12-31"
	var group sync.WaitGroup
	for range 12 {
		group.Go(func() {
			r, e := a.saveReport(ctx, m)
			if e != nil || r.ID != 3 || !r.OK {
				t.Errorf("重复保存 %+v %v", r, e)
			}
		})
	}
	group.Wait()
	for _, kind := range []string{"month", "quarter", "year"} {
		if _, err := a.saveReport(ctx, Mutation{Kind: kind, Day: "2025-01-01", Body: "修订稿"}); err != nil {
			t.Fatal(err)
		}
	}
	page, err = a.archivePage(ctx, "1")
	if err != nil || page.Total != 4 || len(page.Rows) != 4 || page.Rows[3].ID != int64(3) || page.Rows[3].VersionCount != 2 {
		t.Fatal(page, err)
	}
	var count int
	if err = a.db.QueryRowContext(ctx, "select count(*) from report where kind='week'").Scan(&count); err != nil || count != 3 {
		t.Fatal(count, err)
	}
	d, err := a.history(ctx, "1")
	if err != nil {
		t.Fatal(err)
	}
	detail := d.(ArchiveDetail)
	if detail.Body != "初稿\r\n第一项" || len(detail.Versions) != 2 || detail.Versions[0].ID != 3 || detail.Versions[1].ID != 2 {
		t.Fatal(detail)
	}
	if _, err = a.history(ctx, "1000"); err != invalid {
		t.Fatal(err)
	}
	if _, err = a.archivePage(ctx, "0"); err != invalid {
		t.Fatal(err)
	}
	for i := 0; i < 9; i++ {
		if _, err = a.saveReport(ctx, Mutation{Kind: "week", Day: fmt.Sprintf("2024-%02d-01", i+1), Body: "其他周期"}); err != nil {
			t.Fatal(err)
		}
	}
	page, err = a.archivePage(ctx, "2")
	if err != nil || len(page.Rows) != 3 || page.Total != 13 {
		t.Fatal(page, err)
	}
}
func TestArchiveAPI(t *testing.T) {
	app := isolatedApp(t)
	h := app.handler()
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest("POST", "http://"+host+"/api/save", strings.NewReader(`{"kind":"week","day":"2025-01-03","body":"一份周报"}`))
		req.Header.Set("Origin", "http://"+host)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Shiri", "1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		var res SaveResult
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &res) != nil || !res.OK || res.Created != (i == 0) || res.ID != 1 {
			t.Fatal(w.Code, w.Body)
		}
	}
	for _, test := range []struct{ query, match string }{
		{"", "[{\"id\""},
		{"?page=1", "\"total\":1"},
		{"?id=1", "\"body\":\"一份周报\""},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "http://"+host+"/api/history"+test.query, nil))
		if w.Code != 200 || !strings.Contains(w.Body.String(), test.match) {
			t.Fatal(w.Code, w.Body)
		}
	}
}
