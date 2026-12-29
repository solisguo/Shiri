package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// VACUUM INTO captures a consistent database including committed WAL entries.
func (a *App) backup(ctx context.Context) (string, error) {
	if err := os.MkdirAll("backups", 0700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp("backups", ".shiri-*.part")
	if err != nil {
		return "", err
	}
	temp := f.Name()
	defer os.Remove(temp)
	if err = f.Close(); err != nil {
		return "", err
	}
	if _, err = a.db.ExecContext(ctx, "VACUUM INTO ?", temp); err != nil {
		return "", err
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(temp)+"?mode=ro")
	if err != nil {
		return "", err
	}
	var check string
	err = db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&check)
	db.Close()
	if err != nil {
		return "", err
	}
	if check != "ok" {
		return "", fmt.Errorf("备份完整性检查失败")
	}
	output := filepath.Join("backups", "shiri-"+time.Now().In(zone).Format("20060102-150405.000000000")+".sqlite")
	if err = os.Rename(temp, output); err != nil {
		return "", err
	}
	return output, nil
}
