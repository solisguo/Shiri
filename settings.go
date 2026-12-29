package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const configFile = "config.json"

func defaultConfig() Config {
	return Config{Roots: []string{}, Emails: []string{}, Aliases: map[string]string{}, From: fmt.Sprintf("%04d-01-01", time.Now().In(zone).Year()), Minutes: 15, ReportLength: "standard", Appearance: "light"}
}

func validLength(length string) bool {
	return length == "short" || length == "standard" || length == "long"
}

// 始终生成新切片，正在运行的采集可安全使用旧配置。
func normalizeConfig(cfg Config) (Config, error) {
	if _, err := date(cfg.From); err != nil || cfg.From > today() || cfg.Minutes < 1 || cfg.Minutes > 1440 {
		return cfg, fmt.Errorf("%w，起始日期不能晚于今天，同步间隔为 1 到 1440 分钟", invalid)
	}
	if cfg.Appearance == "" {
		cfg.Appearance = "light"
	}
	if cfg.Appearance != "light" && cfg.Appearance != "dark" && cfg.Appearance != "system" {
		return cfg, invalid
	}
	if cfg.ReportLength == "" {
		cfg.ReportLength = "standard"
	}
	if !validLength(cfg.ReportLength) {
		return cfg, invalid
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return cfg, err
	}
	roots := make([]string, 0, len(cfg.Roots))
	seen := map[string]bool{}
	for _, path := range cfg.Roots {
		path = strings.TrimSpace(path)
		if path == "" {
			continue
		}
		if strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
			path = filepath.Join(home, path[2:])
		}
		path = filepath.Clean(path)
		if !filepath.IsAbs(path) || filepath.Dir(path) == path || strings.EqualFold(path, home) || strings.ContainsRune(path, 0) {
			return cfg, fmt.Errorf("%w，请选择具体的项目目录，不能使用主目录或磁盘根目录", invalid)
		}
		if !seen[path] {
			roots = append(roots, path)
			seen[path] = true
		}
	}
	cfg.Roots = roots
	emails := []string{}
	seen = map[string]bool{}
	for _, s := range cfg.Emails {
		s = strings.ToLower(strings.TrimSpace(s))
		if s == "" || seen[s] {
			continue
		}
		if !strings.Contains(s, "@") || strings.ContainsAny(s, " \t\n\r") {
			return cfg, fmt.Errorf("%w，请检查 Git 邮箱", invalid)
		}
		emails = append(emails, s)
		seen[s] = true
	}
	cfg.Emails = emails
	aliases := map[string]string{}
	for raw, name := range cfg.Aliases {
		key := strings.TrimSpace(raw)
		name = strings.TrimSpace(name)
		if key == "" || name == "" || len([]rune(name)) > 120 || strings.ContainsAny(key+name, "\r\n") {
			return cfg, fmt.Errorf("%w，请检查项目名称映射", invalid)
		}
		aliases[key] = name
	}
	cfg.Aliases = aliases
	return cfg, nil
}

func readConfig() (Config, error) {
	cfg := defaultConfig()
	b, err := os.ReadFile(configFile)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if err = json.Unmarshal(b, &cfg); err != nil {
		return cfg, err
	}
	return normalizeConfig(cfg)
}

func (a *App) config() Config {
	a.settings.RLock()
	defer a.settings.RUnlock()
	return a.cfg
}

func (a *App) saveSettings(input Config) (Config, error) {
	cfg, err := normalizeConfig(input)
	if err != nil {
		return cfg, err
	}
	if !a.writer.TryLock() {
		return cfg, busy
	}
	if err = writeSettings(cfg); err != nil {
		a.writer.Unlock()
		return cfg, err
	}
	a.settings.Lock()
	a.cfg = cfg
	a.settings.Unlock()
	a.cache = map[string]string{}
	a.writer.Unlock()
	select {
	case a.reload <- struct{}{}:
	default:
	}
	return cfg, nil
}

func writeSettings(cfg Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(".", "config-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(append(data, '\n')); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), configFile)
}
