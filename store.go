package main

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var ddl string

type App struct {
	db       *sql.DB
	cfg      Config
	writer   sync.Mutex
	settings sync.RWMutex
	cache    map[string]string
	reload   chan struct{}
}

type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

const databaseName = "shiri.sqlite"

func openDB(ctx context.Context, file string) (*sql.DB, error) {
	if file != ":memory:" {
		f, err := os.OpenFile(file, os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			return nil, err
		}
		if err = f.Close(); err != nil {
			return nil, err
		}
	}
	db, err := sql.Open("sqlite", file+"?_pragma=busy_timeout(8000)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err = db.ExecContext(ctx, "PRAGMA journal_mode=WAL; PRAGMA foreign_keys=ON;"+ddl); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func timestamp(at time.Time) string { return at.In(zone).Format(time.RFC3339Nano) }
func revisionTime() string {
	now := time.Now()
	return fmt.Sprintf("%d.%06d", now.Unix(), now.Nanosecond()/1000)
}

func items(ctx context.Context, q queryer, start, end string) ([]Item, error) {
	rows, err := q.QueryContext(ctx, `SELECT id,work_day,source,coalesce(custom_project,project),coalesce(custom_subject,subject),subject,occurred_at,included,evidence,coalesce(mirror_of,0)
	FROM work_item WHERE work_day BETWEEN ? AND ? ORDER BY work_day,occurred_at,id`, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Item{}
	for rows.Next() {
		var it Item
		var raw, at string
		if err = rows.Scan(&it.ID, &it.Day, &it.Source, &it.Project, &it.Subject, &it.Original, &at, &it.Included, &raw, &it.Mirror); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(raw), &it.Evidence); err != nil {
			return nil, err
		}
		if it.At, err = time.Parse(time.RFC3339Nano, at); err != nil {
			return nil, err
		}
		it.At = it.At.In(zone)
		out = append(out, it)
	}
	return out, rows.Err()
}

func days(ctx context.Context, q queryer, start, end string) (map[string]Day, error) {
	rows, err := q.QueryContext(ctx, `SELECT work_day,draft,coalesce(edited,''),edited IS NOT NULL AND edited_revision IS NOT revision,revision
	    FROM day_sheet WHERE work_day BETWEEN ? AND ?`, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Day{}
	for rows.Next() {
		var d Day
		if err = rows.Scan(&d.Date, &d.Draft, &d.Edited, &d.Stale, &d.Version); err != nil {
			return nil, err
		}
		out[d.Date] = d
	}
	return out, rows.Err()
}

// 版本只覆盖已纳入记录。排除项的新增不会让已校订的摘要过期。
func refresh(ctx context.Context, tx *sql.Tx, changed map[string]bool) error {
	if len(changed) == 0 {
		return nil
	}
	keys := make([]string, 0, len(changed))
	for k := range changed {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	list, err := items(ctx, tx, keys[0], keys[len(keys)-1])
	if err != nil {
		return err
	}
	byDay := map[string][]Item{}
	for _, it := range list {
		if it.Included {
			byDay[it.Day] = append(byDay[it.Day], it)
		}
	}
	for _, day := range keys {
		_, err = tx.ExecContext(ctx, `INSERT INTO day_sheet(work_day,draft,revision)
		SELECT ?,?,coalesce(group_concat(id||'/'||changed_at,',' ORDER BY id),'')
		FROM work_item WHERE work_day=? AND included
		ON CONFLICT(work_day) DO UPDATE SET draft=excluded.draft,revision=excluded.revision`, day, digest(byDay[day]), day)
		if err != nil {
			return err
		}
	}
	return nil
}

var busy = errors.New("正在同步，请稍后重试")
var conflict = errors.New("记录已变化，请刷新并核对最新内容")
var invalid = errors.New("请检查日期和填写内容")

func (a *App) syncNow(force bool) (State, error) {
	if !a.writer.TryLock() {
		return State{}, busy
	}
	defer a.writer.Unlock()
	state, list, cache := a.scan(force)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return state, err
	}
	defer tx.Rollback()
	affected := map[string]bool{}
	stamp := revisionTime()
	// Git 提交不可变。为已有提交补录正文只扩充核对依据，不重置人工校订。
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO work_item(work_day,source,source_key,project,subject,occurred_at,included,evidence,changed_at)
	    VALUES (?,?,?,?,?,?,?,?,?)
	    ON CONFLICT(source,source_key) DO UPDATE SET project=excluded.project,subject=excluded.subject,
	      occurred_at=excluded.occurred_at,evidence=excluded.evidence,
	      changed_at=CASE WHEN source='git' AND project=excluded.project AND subject=excluded.subject AND occurred_at=excluded.occurred_at
	                        THEN changed_at ELSE excluded.changed_at END
	    WHERE (project,subject,occurred_at,evidence) IS NOT (excluded.project,excluded.subject,excluded.occurred_at,excluded.evidence)`)
	if err != nil {
		return state, err
	}
	defer stmt.Close()
	for _, it := range list {
		raw, e := json.Marshal(it.Evidence)
		if e != nil {
			return state, e
		}
		tag, e := stmt.ExecContext(ctx, it.Day, it.Source, it.Key, it.Project, it.Subject, timestamp(it.At), it.Included, string(raw), stamp)
		if e != nil {
			return state, e
		}
		if n, e := tag.RowsAffected(); e != nil {
			return state, e
		} else if n > 0 {
			affected[it.Day] = true
			state.Changed++
		}
	}
	if len(affected) > 0 || force {
		// 同一提交只默认纳入一份。手工核对过的选择始终保留。
		rows, e := tx.QueryContext(ctx, `UPDATE work_item AS w SET mirror_of=m.original,
			included=CASE WHEN w.reviewed THEN w.included ELSE m.original IS NULL END,changed_at=?
			FROM (SELECT id,nullif(first_value(id) OVER (
			    PARTITION BY json_extract(evidence,'$.ref')
			    ORDER BY (?2<>'' AND instr(replace(source_key,char(92),'/'),?2)>0) DESC,(mirror_of IS NULL) DESC,id),id) AS original
			    FROM work_item WHERE source='git' AND coalesce(json_extract(evidence,'$.merge'),0)=0) AS m
			WHERE w.id=m.id AND w.mirror_of IS NOT m.original RETURNING work_day`, stamp, a.config().PreferredPath)
		if e != nil {
			return state, e
		}
		for rows.Next() {
			var day string
			if e = rows.Scan(&day); e != nil {
				rows.Close()
				return state, e
			}
			affected[day] = true
		}
		if e = rows.Err(); e != nil {
			return state, e
		}
	}
	if err = refresh(ctx, tx, affected); err != nil {
		return state, err
	}
	state.Time = time.Now().In(zone)
	raw, err := json.Marshal(state)
	if err != nil {
		return state, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO sync_state(name,synced_at,result) VALUES('local',?,?)
	    ON CONFLICT(name) DO UPDATE SET result=excluded.result,synced_at=excluded.synced_at`, timestamp(state.Time), string(raw)); err != nil {
		return state, err
	}
	if err = tx.Commit(); err != nil {
		return state, err
	}
	a.cache = cache
	return state, nil
}

func (a *App) status(ctx context.Context, q queryer) (State, error) {
	var raw string
	var s State
	err := q.QueryRowContext(ctx, "SELECT result FROM sync_state WHERE name='local'").Scan(&raw)
	if err == nil {
		if err = json.Unmarshal([]byte(raw), &s); err != nil {
			return s, err
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return s, err
	}
	cfg := a.config()
	s.Storage = "sqlite"
	s.Roots = cfg.Roots
	s.From = cfg.From
	s.Minutes = cfg.Minutes
	if s.Warnings == nil {
		s.Warnings = []string{}
	}
	return s, nil
}

type Mutation struct {
	ID       int64  `json:"id"`
	Day      string `json:"day"`
	Project  string `json:"project"`
	Subject  string `json:"subject"`
	Included bool   `json:"included"`
	Kind     string `json:"kind"`
	Body     string `json:"body"`
	Version  string `json:"version"`
}

func (a *App) mutate(ctx context.Context, op string, m Mutation) error {
	if op == "save" {
		_, err := a.saveReport(ctx, m)
		return err
	}
	if !a.writer.TryLock() {
		return busy
	}
	defer a.writer.Unlock()
	day, err := date(m.Day)
	if err != nil || m.Day > today() {
		return invalid
	}
	m.Project = tidy(m.Project)
	m.Subject = tidy(m.Subject)
	m.Body = strings.TrimSpace(m.Body)
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	switch op {
	case "entry":
		if m.Project == "" || m.Subject == "" || len([]rune(m.Project)) > 120 || len([]rune(m.Subject)) > 4000 {
			return invalid
		}
		if m.ID == 0 {
			at := time.Now().In(zone)
			if m.Day != today() {
				at = day.Add(12 * time.Hour)
			}
			_, err = tx.ExecContext(ctx, `INSERT INTO work_item(work_day,source,source_key,project,subject,occurred_at,evidence,changed_at)
			VALUES (?,'manual',lower(hex(randomblob(16))),?,?,?,'{"repo":"手工补记"}',?)`, m.Day, m.Project, m.Subject, timestamp(at), revisionTime())
			if err != nil {
				return err
			}
		} else {
			tag, e := tx.ExecContext(ctx, `UPDATE work_item SET custom_project=nullif(?1,project),custom_subject=nullif(?2,subject),
				included=?3,reviewed=1,changed_at=CASE WHEN (coalesce(custom_project,project),coalesce(custom_subject,subject),included)
				IS NOT (?1,?2,?3) THEN ?4 ELSE changed_at END
				WHERE id=?5 AND work_day=?6`, m.Project, m.Subject, m.Included, revisionTime(), m.ID, m.Day)
			if e != nil {
				return e
			}
			if n, e := tag.RowsAffected(); e != nil {
				return e
			} else if n != 1 {
				return conflict
			}
		}
		err = refresh(ctx, tx, map[string]bool{m.Day: true})
	case "brief":
		if len([]rune(m.Body)) > 10000 {
			return invalid
		}
		tag, e := tx.ExecContext(ctx, `UPDATE day_sheet SET edited=nullif(?,''),edited_revision=revision WHERE work_day=? AND revision=? AND revision<>''`, m.Body, m.Day, m.Version)
		if e != nil {
			return e
		}
		if n, e := tag.RowsAffected(); e != nil {
			return e
		} else if n != 1 {
			return conflict
		}
	default:
		return invalid
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}
func (a *App) data(ctx context.Context, kind, day string, withItems bool) (map[string]any, error) {
	return a.reportData(ctx, kind, day, withItems, "")
}
func (a *App) reportData(ctx context.Context, kind, day string, withItems bool, length string) (map[string]any, error) {
	if length == "" && kind == "week" {
		length = a.config().ReportLength
	}
	budget := 200
	switch length {
	case "", "standard":
	case "short":
		budget = 110
	case "long":
		budget = 360
	default:
		return nil, invalid
	}
	from, to, err := bounds(kind, day)
	if err != nil {
		return nil, invalid
	}
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	start, end := from.Format(layout), to.Format(layout)
	cutoff := today()
	list, err := items(ctx, tx, start, min(cutoff, end))
	if err != nil {
		return nil, err
	}
	sheets, err := days(ctx, tx, start, min(cutoff, end))
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	selected := []Item{}
	grouped := map[string][]Item{}
	for _, it := range list {
		if it.Included {
			counts[it.Day]++
			grouped[it.Day] = append(grouped[it.Day], it)
		}
		if (withItems && it.Included) || (!withItems && it.Day == day) {
			if it.Source == "codex" && !authored(it) {
				resolved := sessionPoint(it)
				it.Summary = resolved.text
				if it.Summary == "" && usableSentence(it.Evidence.Title) {
					it.Summary = it.Evidence.Title
				}
				if resolved.limit != "" {
					it.Summary += "。" + resolved.limit
				}
			}
			selected = append(selected, it)
		}
	}
	// 旧库的自动稿在读取时同样使用当前规则，不改变人工稿和依据版本。
	if kind == "week" || withItems {
		for k, slice := range grouped {
			d := sheets[k]
			d.Date = k
			d.Draft = digestLimit(slice, budget)
			sheets[k] = d
		}
	}
	r := generate(kind, from, to, list, sheets)
	out := map[string]any{"report": r, "today": cutoff, "counts": counts}
	if withItems {
		// 素材不导出原先包含已排除项的过期人工小结。
		for key, d := range sheets {
			if counts[key] == 0 {
				delete(sheets, key)
			} else if d.Stale {
				d.Edited = ""
				sheets[key] = d
			}
		}
		out["days"] = sheets
		out["items"] = selected
	} else if kind == "week" {
		out["day"] = sheets[day]
		out["items"] = selected
	}
	if withItems {
		return out, tx.Commit()
	}
	calendar, err := tx.QueryContext(ctx, "SELECT work_day, count(*) FROM work_item WHERE included AND work_day <= ? GROUP BY work_day", cutoff)
	if err != nil {
		return nil, err
	}
	dailyCounts := map[string]int{}
	for calendar.Next() {
		var date string
		var count int
		if err = calendar.Scan(&date, &count); err != nil {
			calendar.Close()
			return nil, err
		}
		dailyCounts[date] = count
	}
	if err = calendar.Err(); err != nil {
		return nil, err
	}
	out["calendar"] = dailyCounts
	s, err := a.status(ctx, tx)
	if err != nil {
		return nil, err
	}
	out["defaultLength"] = a.config().ReportLength
	out["state"] = s
	return out, tx.Commit()
}

func (a *App) search(ctx context.Context, q string) ([]Item, error) {
	return a.searchPage(ctx, q, "")
}
func (a *App) searchPage(ctx context.Context, q, page string) ([]Item, error) {
	limit, offset, err := pagination(page, 80)
	if err != nil {
		return nil, err
	}
	q = strings.TrimSpace(q)
	if q == "" || len(q) > 600 {
		return nil, invalid
	}
	rows, err := a.db.QueryContext(ctx, `SELECT id,work_day,coalesce(custom_project,project),coalesce(custom_subject,subject),included
  FROM work_item WHERE instr(lower(project||' '||coalesce(custom_project,'')||' '||coalesce(custom_subject,'')||' '||subject||' '||evidence),lower(?))>0
  ORDER BY work_day DESC,occurred_at DESC,id DESC LIMIT ? OFFSET ?`, q, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Item{}
	for rows.Next() {
		var x Item
		if err = rows.Scan(&x.ID, &x.Day, &x.Project, &x.Subject, &x.Included); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
