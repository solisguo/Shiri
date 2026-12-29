package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const layout = "2006-01-02"

var zone, _ = time.LoadLocation("Asia/Shanghai")

func today() string                    { return time.Now().In(zone).Format(layout) }
func date(s string) (time.Time, error) { return time.ParseInLocation(layout, s, zone) }
func bounds(kind, day string) (time.Time, time.Time, error) {
	t, err := date(day)
	if err != nil {
		return t, t, err
	}
	y, m, _ := t.Date()
	from := t
	switch kind {
	case "week":
		from = t.AddDate(0, 0, -(int(t.Weekday())+6)%7)
		return from, from.AddDate(0, 0, 6), nil
	case "month":
	case "quarter":
		m = (m-1)/3*3 + 1
	case "year":
		m = 1
	default:
		return t, t, fmt.Errorf("无效周期")
	}
	from = time.Date(y, m, 1, 0, 0, 0, 0, zone)
	return from, from.AddDate(0, map[string]int{"month": 1, "quarter": 3, "year": 12}[kind], -1), nil
}

type Day struct {
	Date    string `json:"date"`
	Draft   string `json:"draft"`
	Edited  string `json:"edited"`
	Stale   bool   `json:"stale"`
	Version string `json:"version"`
}
type Report struct {
	Kind     string   `json:"kind"`
	Start    string   `json:"start"`
	End      string   `json:"end"`
	Title    string   `json:"title"`
	Body     string   `json:"body"`
	Count    int      `json:"count"`
	Dates    int      `json:"dates"`
	Projects int      `json:"projects"`
	Missing  []string `json:"missing"`
	Stale    []string `json:"stale"`
	Review   []string `json:"review"`
}

func useful(s string) string {
	return strings.TrimSpace(strings.Trim(s, "。；， 、."))
}
func reportLine(it Item) string {
	p := itemPoint(it)
	if p.text == "" {
		return ""
	}
	if p.limit != "" && !strings.Contains(p.text, p.limit) {
		return p.text + "。" + p.limit
	}
	return p.text
}
func groups(items []Item) (map[string][]string, []string) {
	result := map[string][]string{}
	order := []string{}
	seen := map[string]bool{}
	for _, src := range []string{"manual", "codex", "git"} {
		for _, it := range items {
			if !it.Included || it.Source != src {
				continue
			}
			s := reportLine(it)
			if s == "" || seen[it.Project+"\x00"+s] {
				continue
			}
			seen[it.Project+"\x00"+s] = true
			if len(result[it.Project]) == 0 {
				order = append(order, it.Project)
			}
			result[it.Project] = append(result[it.Project], s)
		}
	}
	return result, order
}

// 长周期按完整事项取舍，不在 API 名称或限制条件之前截断。
func fit(texts []string, limit int) string {
	var chosen []string
	for _, text := range texts {
		cost := utf8.RuneCountInString(text) + 1
		if text == "" || cost > limit && len(chosen) > 0 {
			continue
		}
		chosen = append(chosen, text)
		limit -= cost
		if limit < 6 {
			break
		}
	}
	if len(chosen) == 0 {
		return "暂无可直接汇报的内容，需复核原始记录"
	}
	return strings.Join(chosen, "；")
}
func (d Day) body() string {
	if d.Edited != "" && !d.Stale {
		return d.Edited
	}
	return d.Draft
}
func generate(kind string, from, to time.Time, items []Item, sheets map[string]Day) Report {
	label := map[string]string{"week": "工作周报", "month": "工作月报", "quarter": "季度工作报告", "year": "年度工作报告"}[kind]
	r := Report{Kind: kind, Title: label, Start: from.Format(layout), End: to.Format(layout), Missing: []string{}, Stale: []string{}, Review: []string{}}
	byProject := map[string][]Item{}
	counts := map[string]int{}
	byDate := map[string][]Item{}
	cutoff := today()
	for _, it := range items {
		if !it.Included || it.Day < r.Start || it.Day > r.End || it.Day > cutoff {
			continue
		}
		counts[it.Source]++
		byDate[it.Day] = append(byDate[it.Day], it)
		byProject[it.Project] = append(byProject[it.Project], it)
		r.Count++
	}
	r.Dates = len(byDate)
	r.Projects = len(byProject)
	var b strings.Builder
	fmt.Fprintf(&b, "# %s（%s 至 %s）\n", label, r.Start, r.End)
	weekdays := []string{"日", "一", "二", "三", "四", "五", "六"}
	for t := from; !t.After(to) && t.Format(layout) <= cutoff; t = t.AddDate(0, 0, 1) {
		k := t.Format(layout)
		d := sheets[k]
		if len(byDate[k]) == 0 {
			if t.Weekday() != 0 && t.Weekday() != 6 {
				r.Missing = append(r.Missing, k)
			}
			continue
		}
		if d.Stale {
			r.Stale = append(r.Stale, k)
		}
		if kind == "week" {
			body := d.body()
			if body == "" && d.Date == "" {
				body = digest(byDate[k])
			}
			if body == "" {
				r.Review = append(r.Review, k)
				continue
			}
			fmt.Fprintf(&b, "\n## %d月%d日（周%s）\n\n%s\n", t.Month(), t.Day(), weekdays[t.Weekday()], body)
		}
	}
	if r.Count == 0 || kind == "week" && len(r.Review) == r.Dates {
		return r
	}
	if kind != "week" {
		fmt.Fprintf(&b, "\n本期有 %d 天工作记录，涉及 %d 个项目。共纳入 %d 条提交、%d 条会话日记和 %d 条手工记录。\n", r.Dates, r.Projects, counts["git"], counts["codex"], counts["manual"])
		keys := make([]string, 0, len(byProject))
		for k := range byProject {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool {
			a, c := len(byProject[keys[i]]), len(byProject[keys[j]])
			if a == c {
				return keys[i] < keys[j]
			}
			return a > c
		})
		for _, name := range keys {
			list := byProject[name]
			fmt.Fprintf(&b, "\n## %s\n\n", name)
			groupsByTime := map[string][]Item{}
			order := []string{}
			for _, it := range list {
				dt, _ := date(it.Day)
				var key string
				switch kind {
				case "month":
					key = fmt.Sprintf("%d月%d日", dt.Month(), dt.Day())
				case "quarter":
					key = fmt.Sprintf("%d月", dt.Month())
				case "year":
					key = fmt.Sprintf("第%d季度", (dt.Month()-1)/3+1)
				}
				if groupsByTime[key] == nil {
					order = append(order, key)
				}
				groupsByTime[key] = append(groupsByTime[key], it)
			}
			for n, k := range order {
				block := groupsByTime[k]
				g, _ := groups(block)
				texts := g[name]
				limit := map[string]int{"month": 148, "quarter": 220, "year": 260}[kind]
				// 长周期优先选择覆盖不同时段的成果，提要外的记录仍留在明细。
				if len(texts) > 8 {
					samples := []string{}
					for i := 0; i < 8; i++ {
						samples = append(samples, texts[i*(len(texts)-1)/7])
					}
					texts = samples
				}
				fmt.Fprintf(&b, "%d. %s（%d 条） · %s。\n", n+1, k, len(block), fit(texts, limit))
			}
		}
	}
	r.Body = strings.TrimSpace(b.String())
	return r
}
