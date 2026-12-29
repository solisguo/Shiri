package main

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"
)

const pageSize = 10

func pagination(page string, fallback int) (int, int, error) {
	if page == "" {
		return fallback, 0, nil
	}
	n, err := strconv.Atoi(page)
	if err != nil || n < 1 || n > 1000000 {
		return 0, 0, invalid
	}
	return pageSize, (n - 1) * pageSize, nil
}

type SaveResult struct {
	OK      bool  `json:"ok"`
	ID      int64 `json:"id"`
	Created bool  `json:"created"`
}

// 一个写事务只对比该周期的最新稿，允许用户有意恢复早期内容。
func (a *App) saveReport(ctx context.Context, m Mutation) (SaveResult, error) {
	var res SaveResult
	from, to, err := bounds(m.Kind, m.Day)
	body := strings.TrimSpace(strings.ReplaceAll(m.Body, "\r\n", "\n"))
	if err != nil || m.Day > today() || body == "" {
		return res, invalid
	}
	start, end := from.Format(layout), to.Format(layout)
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return res, err
	}
	defer tx.Rollback()
	var same bool
	err = tx.QueryRowContext(ctx, `SELECT id, replace(body,char(13)||char(10),char(10))=?
		FROM report WHERE kind=? AND period_start=? AND period_end=? ORDER BY id DESC LIMIT 1`,
		body, m.Kind, start, end).Scan(&res.ID, &same)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return res, err
	}
	if !same {
		err = tx.QueryRowContext(ctx, `INSERT INTO report(kind,period_start,period_end,body,created_at) VALUES (?,?,?,?,?) RETURNING id`,
			m.Kind, start, end, body, timestamp(time.Now())).Scan(&res.ID)
		if err != nil {
			return res, err
		}
		res.Created = true
	}
	if err = tx.Commit(); err != nil {
		return SaveResult{}, err
	}
	res.OK = true
	return res, nil
}

type Archive struct {
	ID           int64  `json:"id"`
	Kind         string `json:"kind"`
	Start        string `json:"start"`
	End          string `json:"end"`
	Created      string `json:"created"`
	VersionCount int    `json:"versionCount"`
}
type ArchivePage struct {
	Rows  []Archive `json:"rows"`
	Total int       `json:"total"`
}

func (a *App) archivePage(ctx context.Context, page string) (ArchivePage, error) {
	out := ArchivePage{Rows: []Archive{}}
	limit, offset, err := pagination(page, -1)
	if err != nil {
		return out, err
	}
	// 保留全部旧编号，列表只取每个周期的最后一份，正文相同的算作同一版。
	rows, err := a.db.QueryContext(ctx, `SELECT r.id,r.kind,r.period_start,r.period_end,r.created_at,g.versions,count(*) OVER ()
		FROM (SELECT max(id) AS latest,count(DISTINCT replace(body,char(13)||char(10),char(10))) AS versions
		      FROM report GROUP BY kind,period_start,period_end) g JOIN report r ON r.id=g.latest
		ORDER BY r.period_start DESC,r.period_end DESC,r.id DESC LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var r Archive
		if err = rows.Scan(&r.ID, &r.Kind, &r.Start, &r.End, &r.Created, &r.VersionCount, &out.Total); err != nil {
			return out, err
		}
		out.Rows = append(out.Rows, r)
	}
	return out, rows.Err()
}

type ArchiveVersion struct {
	ID      int64  `json:"id"`
	Created string `json:"created"`
}
type ArchiveDetail struct {
	ID       int64            `json:"id"`
	Kind     string           `json:"kind"`
	Start    string           `json:"start"`
	End      string           `json:"end"`
	Body     string           `json:"body"`
	Versions []ArchiveVersion `json:"versions"`
}

func (a *App) history(ctx context.Context, id string) (any, error) {
	if id == "" {
		page, err := a.archivePage(ctx, "")
		return page.Rows, err
	}
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil || n <= 0 {
		return nil, invalid
	}
	var d ArchiveDetail
	err = a.db.QueryRowContext(ctx, `SELECT id,kind,period_start,period_end,body FROM report WHERE id=?`, n).Scan(&d.ID, &d.Kind, &d.Start, &d.End, &d.Body)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, invalid
	}
	if err != nil {
		return nil, err
	}
	rows, err := a.db.QueryContext(ctx, `SELECT r.id,r.created_at FROM report r JOIN (
	SELECT max(id) AS id FROM report WHERE kind=? AND period_start=? AND period_end=?
	GROUP BY replace(body,char(13)||char(10),char(10))) v ON v.id=r.id ORDER BY r.id DESC`, d.Kind, d.Start, d.End)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var v ArchiveVersion
		if err = rows.Scan(&v.ID, &v.Created); err != nil {
			return nil, err
		}
		d.Versions = append(d.Versions, v)
	}
	return d, rows.Err()
}
