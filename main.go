package main

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
	_ "time/tzdata"
)

//go:embed web/*
var assets embed.FS

var host = "127.0.0.1:3334"

func (a *App) api(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	q := r.URL.Query()
	day := q.Get("date")
	if day == "" {
		day = today()
	}
	kind := q.Get("kind")
	if kind == "" {
		kind = "week"
	}
	op := strings.TrimPrefix(r.URL.Path, "/api/")
	ctx := r.Context()
	var result any = map[string]bool{"ok": true}
	var err error
	switch r.Method {
	case "GET":
		switch op {
		case "data", "material":
			result, err = a.reportData(ctx, kind, day, op == "material", q.Get("length"))
			if err == nil && op == "material" {
				w.Header().Set("Content-Disposition", "attachment; filename=shiri-"+kind+"-"+day+".json")
			}
		case "search":
			result, err = a.searchPage(ctx, q.Get("q"), q.Get("page"))
		case "history":
			if q.Get("id") != "" || q.Get("page") == "" {
				result, err = a.history(ctx, q.Get("id"))
			} else {
				result, err = a.archivePage(ctx, q.Get("page"))
			}
		case "settings":
			result = a.config()
		case "status":
			result, err = a.status(ctx, a.db)
		default:
			err = invalid
		}
	case "POST":
		if r.Header.Get("Origin") != "http://"+host || r.Header.Get("X-Shiri") != "1" || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			http.Error(w, "拒绝请求", 403)
			return
		}
		if op == "sync" {
			result, err = a.syncNow(true)
		} else if op == "backup" {
			var file string
			file, err = a.backup(ctx)
			result = map[string]string{"file": file}
		} else if op == "settings" {
			var cfg Config
			decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
			decoder.DisallowUnknownFields()
			if decoder.Decode(&cfg) != nil || decoder.Decode(new(any)) != io.EOF {
				err = invalid
			} else {
				result, err = a.saveSettings(cfg)
			}
		} else {
			var m Mutation
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&m) != nil {
				err = invalid
			} else if op == "save" {
				result, err = a.saveReport(ctx, m)
			} else {
				err = a.mutate(ctx, op, m)
			}
		}
	default:
		err = invalid
	}
	if err != nil {
		message := "操作失败，请检查 SQLite 数据库和后台日志"
		status := 500
		if errors.Is(err, busy) || errors.Is(err, conflict) || errors.Is(err, invalid) {
			status = 409
			message = err.Error()
		} else {
			log.Println(op, err)
		}
		w.WriteHeader(status)
		result = map[string]string{"error": message}
	}
	json.NewEncoder(w).Encode(result)
}
func (a *App) handler() http.Handler {
	dir, _ := fs.Sub(assets, "web")
	server := http.FileServer(http.FS(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+host) || (r.Header.Get("Sec-Fetch-Site") == "cross-site" && strings.HasPrefix(r.URL.Path, "/api/")) {
			http.Error(w, "仅限本机访问", 403)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			a.api(w, r)
			return
		}
		server.ServeHTTP(w, r)
	})
}
func main() {
	cfg, err := readConfig()
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()
	var db *sql.DB
	if len(os.Args) > 1 && os.Args[1] == "material" {
		db, err = sql.Open("sqlite", "file:"+databaseName+"?mode=ro&_pragma=busy_timeout(5000)")
	} else {
		db, err = openDB(ctx, databaseName)
	}
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	a := &App{cfg: cfg, db: db, cache: map[string]string{}, reload: make(chan struct{}, 1)}
	if len(os.Args) > 1 && os.Args[1] == "backup" {
		file, e := a.backup(ctx)
		if e != nil {
			log.Fatal(e)
		}
		log.Println("已备份并验证", file)
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "init" {
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "material" {
		if len(os.Args) != 4 {
			log.Fatal("用法 shiri material week|month|quarter|year YYYY-MM-DD")
		}
		data, err := a.data(ctx, os.Args[2], os.Args[3], true)
		if err != nil {
			log.Fatal(err)
		}
		if err = json.NewEncoder(os.Stdout).Encode(data); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "sync" {
		state, err := a.syncNow(true)
		if err != nil {
			log.Fatal(err)
		}
		json.NewEncoder(os.Stdout).Encode(state)
		return
	}
	go func() {
		for {
			if _, err := a.syncNow(false); err != nil {
				log.Println("采集失败", err)
			}
			select {
			case <-time.After(time.Duration(a.config().Minutes) * time.Minute):
			case <-a.reload:
			}
		}
	}()
	srv := http.Server{Addr: host, Handler: a.handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	if len(os.Args) > 1 && os.Args[1] == "desktop" {
		// Windows 便携版随父进程的控制管道关闭退出。
		go func() {
			_, _ = io.Copy(io.Discard, os.Stdin)
			_ = srv.Shutdown(context.Background())
		}()
	}
	if err = srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
