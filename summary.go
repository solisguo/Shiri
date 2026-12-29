package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// 每个事项先保留业务结论，再按篇幅补充验证或处理细节。限制条件始终跟随结论。
type point struct {
	project, text, detail, limit string
	source, ref, evidence        string
	priority                     int
	human                        bool
}

var (
	subjectLabel      = regexp.MustCompile(`^(?:提交说明|提交内容|本次提交)[：:]\s*`)
	timePrefix        = regexp.MustCompile(`^\d{2}:\d{2}\s+`)
	timeInText        = regexp.MustCompile(`截至\s*\d{4}-\d\d-\d\d(?: \d\d:\d\d(?::\d\d)?)?[，, ]*`)
	questionMark      = regexp.MustCompile(`(?:第\s*[0-9、～~ /]+\s*题|[?？]|本轮已结束|下一题|待确认 0 项|我理解你的目标|如下|以上内容|当前对话|你提供|你可以|请确认|刷新.*即可使用|不再重复询问|远端核验|提交编号|已核验远端|个版本供|两个版本|已发出)`)
	unfinished        = regexp.MustCompile(`(?:如下|包括|会返回|现在返回|分别是|分别为|返回以下|返回了|会自动|已改为|修改为|可以|如下所示|该接口|本次|结果是|[：:…]|\.{3})$`)
	lowValue          = regexp.MustCompile(`(?i)^(?:(?:修改|更新|添加|调整)?\.?gitignore(?:文件)?|(?:添加|删除|修改|增加)?排查日志|问题(?:修改|修复)|更新|调整|修改|优化|修复|无标题提交|工作会话|(?:update|chore|fix)(?: bug)?|合并代码|解决冲突)$`)
	outcome           = regexp.MustCompile(`^(?:已|已经)?(?:完成|新增|增加|修复|修正|解决|调整|统一|修改|更新|实现|完善|优化|排查|定位|确认|明确|整理|核对|核验|梳理|修订|设计|编写|接入|扩展|补充|补齐|支持|适配|移除|恢复|删除|撤销|回滚|简化|修补|保留|重构|拆分|限制|验证|校验|处理|避免|允许|检查|展示|区分|对接)`)
	verification      = regexp.MustCompile(`(?:\d+\s*项.*(?:通过|测试|校验)|(?:检查|测试|构建|核验|验证|校验|解析|编译|回归|验收).{0,7}(?:通过|完成|一致|成功|失败)|通过.{0,16}(?:检查|验证|测试|解析|校验)|已上线|已部署)`)
	qualifier         = regexp.MustCompile(`(?:(?:尚未|暂未|仍未|并未|没有|未能|未做|未在|未)(?:正式|实际|执行|进行|完成|全量|现场|在线|完整|端到端|生产环境|上库|重新|通过|写入|验证|部署|测试|回归|联调|验收|运行|提交|发布|落地|上线|解决|实现|开发)|待(?:对接|确认|核对|验证|联调|测试|验收|复核|上线|部署|解决)|仍需|仍有.{0,12}待|仅(?:在本地|做了?|通过|完成|进行)|(?:测试|构建|回归|验证|检查|部署)失败|暂不具备|不代表|还需)`)
	genericAck        = regexp.MustCompile(`^(?:(?:前端|后端)?已(?:经)?(?:修改|优化|调整|修复|处理|确认|完成|提交|推送|校验|更新|实现|核验|验证)(?:完成|成功|通过|一致|优化|修订|调整|开发)?|可以|好的|确认|结论|本次修改|说明|已按要求完成|验证结果|项目级.{0,4}统计|本次已确认)$`)
	briefRevision     = regexp.MustCompile(`^(?:已)?(?:按.*)?完成(?:正式)?修订$`)
	needsConfirmation = regexp.MustCompile(`^(?:重新梳理后，)?(?:目前)?需要与([^，。]{1,20})确认的有\s*(\d+)\s*项`)
	verbStart         = regexp.MustCompile(`^(?:完成|新增|增加|修复|修正|调整|修改|更新|完善|优化|排查|定位|明确|整理|核对|核验|梳理|修订|编写|接入|扩展|补充|补齐|适配|恢复|简化|重构|拆分|验证|解决|处理|检查|对接)`)
)

func authored(it Item) bool {
	return it.Source == "manual" || it.Original != "" && it.Subject != it.Original
}

func gitLine(s string) string {
	s = useful(prefix.ReplaceAllString(s, ""))
	if outcome.MatchString(s) {
		return s
	}
	for _, pair := range [][2]string{{"错误修改", "修复"}, {"问题修改", "修复"}, {"修复", "修复"}, {"修正", "修正"}, {"修改", "调整"}, {"优化", "优化"}, {"完善", "完善"}, {"扩充", "扩充"}} {
		stem, ok := strings.CutSuffix(s, pair[0])
		if !ok || utf8.RuneCountInString(stem) < 3 {
			continue
		}
		if pair[1] == "修复" && !containsAny(stem, "错误", "失败", "异常", "重复", "问题", "超时", "丢失", "缺失", "冲突", "不正确", "无效") {
			stem += "问题"
		}
		return pair[1] + stem
	}
	return s
}

func containsAny(s string, words ...string) bool {
	for _, word := range words {
		if strings.Contains(s, word) {
			return true
		}
	}
	return false
}

func usableSentence(s string) bool {
	return s != "" && !questionMark.MatchString(s) && !unfinished.MatchString(s) && !techRef.MatchString(s) &&
		!secrets.MatchString(s) && !containsAny(s, "已隐去", "已隐藏", "…", "无标题提交", "未提取到", "http://", "https://") &&
		!strings.HasPrefix(s, "Merge ") && !strings.HasPrefix(s, "我会") && !strings.HasPrefix(s, "我将") &&
		!strings.HasPrefix(s, "请") && !strings.HasPrefix(s, "建议") && !strings.HasPrefix(s, "如果你")
}

func tidySentence(s string) string {
	s = useful(timePrefix.ReplaceAllString(strings.TrimSpace(s), ""))
	s = useful(skip.ReplaceAllString(s, ""))
	if subjectLabel.MatchString(s) {
		s = gitLine(subjectLabel.ReplaceAllString(s, ""))
	}
	s = strings.TrimPrefix(s, "已确认，")
	s = strings.TrimPrefix(s, "已完成优化，")
	s = timeInText.ReplaceAllString(s, "")
	s = needsConfirmation.ReplaceAllString(s, "仍需与${1}确认 ${2} 项")
	return strings.TrimSpace(s)
}

// 会话标题有时只是提问，结果可能在更早的轮次；按结果句本身选取，不拼接对话记录。
func sessionPoint(it Item) point {
	title := useful(it.Evidence.Title)
	if !usableSentence(title) || lowValue.MatchString(title) || utf8.RuneCountInString(title) > 42 {
		title = ""
	}
	lines := it.Evidence.Lines
	if len(lines) == 0 {
		lines = []string{it.Subject}
	}
	p := point{project: it.Project, source: "codex", priority: 35, evidence: strings.Join(lines, "\n")}
	best := -1
	for _, line := range lines {
		segments := sentences(line)
		for i, raw := range segments {
			s := tidySentence(raw)
			if (s == title && len(it.Evidence.Lines) == 0) || !usableSentence(s) || genericAck.MatchString(s) || lowValue.MatchString(s) {
				continue
			}
			if briefRevision.MatchString(s) && title != "" && !outcome.MatchString(title) {
				s = "修订" + title
			}
			if utf8.RuneCountInString(s) < 6 || utf8.RuneCountInString(s) > 135 ||
				containsAny(s, "已提交并推送", "已修复并推送", "已推送至", "已推送到", "已完成提交", "后端已修改完成，前端未改动", "已重新连接", "已转换完成，提供", "已全部确认", "本轮新增", "之前主动跳过", "需求最终确认", "本次查库", "一、", "二、") {
				continue
			}
			score := 0
			if outcome.MatchString(s) {
				score += 5
			}
			if strings.HasPrefix(s, "已") && outcome.MatchString(s) {
				score += 4
			}
			if containsAny(s, "设计文档", "实施计划", "完成修订", "修复", "查明", "已全部", "已完成", "已解决") {
				score += 4
			}
			if title != "" && strings.Contains(s, title) {
				score += 5
			}
			if qualifier.MatchString(s) {
				score += 2
			}
			if verification.MatchString(s) {
				score += 3
			}
			if utf8.RuneCountInString(s) > 62 {
				score -= 3
			}
			if containsAny(s, "口径如下", "维持原方案", "按上述", "之前", "这个", "你的", "代码位置", "这里", "可以看到", "最新代码", "默认使用", "我已", "建议", "本轮", "如下", "第一个", "你给", "当前代码", "信息确认", "还有一个", "后续", "写成", "暂不修改", "不需要修改", "按下面", "本次已") {
				score -= 7
			}
			if score < best || (score == best && i > 0) {
				continue
			}
			best = score
			p.text, p.detail, p.limit = s, "", ""
			for _, other := range segments {
				c := tidySentence(other)
				if c == s || !usableSentence(c) || genericAck.MatchString(c) || utf8.RuneCountInString(c) < 5 && !qualifier.MatchString(c) || briefRevision.MatchString(c) || containsAny(c, "其中，", "按全部确认", "已完成优化", "详情见", "可以，", "待确认 0", "你提供", "本轮", "我会", "一、", "二、") {
					continue
				}
				if qualifier.MatchString(c) {
					p.limit = c
				} else if verification.MatchString(c) || (p.detail == "" && outcome.MatchString(c) && !strings.HasPrefix(c, "已提交")) {
					p.detail = c
				}
			}
		}
	}
	if best < 1 {
		p.text, p.detail, p.limit = "", "", ""
	}
	// 避免把希望实现的会话标题当作已完成的工作。
	if title != "" && p.text != "" && !strings.Contains(p.text, title) {
		switch {
		case strings.HasPrefix(p.text, "仍需") && strings.HasPrefix(title, "梳理"):
			p.text = title + "，" + p.text
		case strings.HasPrefix(p.text, "支持") && strings.HasPrefix(title, "优化") && strings.Contains(p.evidence, "已完成优化"):
			p.text = title + "，" + p.text
		case strings.HasPrefix(title, "查询") && strings.Contains(p.text, "已全部") && strings.Contains(p.text, "，"):
			p.text = "核对" + strings.TrimPrefix(title, "查询") + "，" + p.text[strings.LastIndex(p.text, "，")+len("，"):]
		}
	}
	if strings.HasPrefix(p.text, "已完成") && strings.Contains(p.text, "设计文档修订") {
		p.text = "修订" + strings.Replace(strings.TrimPrefix(p.text, "已完成"), "设计文档修订", "设计文档", 1)
	}
	if best >= 8 {
		p.priority = 55
	}
	return p
}

func itemPoint(it Item) point {
	if authored(it) {
		return point{project: it.Project, text: useful(it.Subject), human: true, priority: 100, source: it.Source}
	}
	if it.Source == "codex" {
		return sessionPoint(it)
	}
	p := point{project: it.Project, text: gitLine(it.Subject), source: it.Source, ref: it.Evidence.Ref, priority: 40}
	if !usableSentence(p.text) || lowValue.MatchString(p.text) {
		p.text = ""
	}
	for _, line := range it.Evidence.Lines {
		s := tidySentence(line)
		if !usableSentence(s) || s == p.text || utf8.RuneCountInString(s) < 6 && !qualifier.MatchString(s) || lowValue.MatchString(s) {
			continue
		}
		if p.text == "" {
			p.text = s
			continue
		}
		if qualifier.MatchString(s) {
			p.limit = s
		} else if p.detail == "" || verification.MatchString(s) && !verification.MatchString(p.detail) {
			p.detail = s
		}
	}
	if p.detail != "" {
		p.priority += 10
	}
	if p.limit != "" {
		p.priority += 10
	}
	if utf8.RuneCountInString(p.text) < 8 {
		p.priority -= 8
	}
	return p
}

func workKey(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

func referencesCommit(p, other point) bool {
	return p.source == "codex" && other.source == "git" && len(other.ref) >= 8 && strings.Contains(p.evidence, other.ref[:8])
}

// 只有明确的同一提交、完整包含关系或高度相似的措辞才合并。不同数字或相反状态要分开。
func sameTask(a, b point) bool {
	x, y := workKey(a.text), workKey(b.text)
	if x == y {
		return true
	}
	if a.human && b.human {
		return false
	}
	if referencesCommit(a, b) || referencesCommit(b, a) {
		return true
	}
	if len(x) > len(y) {
		x, y = y, x
	}
	if utf8.RuneCountInString(x) < 6 {
		return false
	}
	digits := func(s string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsNumber(r) {
				return r
			}
			return -1
		}, s)
	}
	if digits(x) != digits(y) {
		return false
	}
	for _, token := range []string{"取消", "恢复", "撤销", "回滚", "不支持", "不再", "移除", "删除", "禁用", "关闭", "未", "不允许", "失败", "仅", "修复", "新增", "导入", "导出", "查询", "前端", "后端"} {
		if strings.Contains(x, token) != strings.Contains(y, token) {
			return false
		}
	}
	if strings.Contains(y, x) {
		return true
	}
	// 相同项目内，比较业务词对，保留同一主题下不同动词和不同对象。
	runes := []rune(x)
	hits := 0
	for i := 1; i < len(runes); i++ {
		if strings.Contains(y, string(runes[i-1:i+1])) {
			hits++
		}
	}
	return hits*100 >= 80*(len(runes)-1)
}

func combinePoints(a, b point) point {
	if !a.human && (referencesCommit(a, b) || b.priority > a.priority && !referencesCommit(b, a)) {
		a, b = b, a
	}
	if !a.human && !b.human {
		if a.limit == "" && qualifier.MatchString(b.text) && !strings.Contains(a.text, b.text) {
			a.limit = b.text
		}
		if a.limit == "" && !strings.Contains(a.text, b.limit) {
			a.limit = b.limit
		}
		if a.detail == "" && verification.MatchString(b.detail) {
			a.detail = b.detail
		}
	}
	return a
}

func dailyPoints(items []Item) []point {
	var points []point
	for _, it := range items {
		if !it.Included {
			continue
		}
		p := itemPoint(it)
		if p.text == "" {
			continue
		}
		merged := false
		for i, old := range points {
			if old.project == p.project && sameTask(old, p) {
				points[i] = combinePoints(old, p)
				merged = true
				break
			}
		}
		if !merged {
			points = append(points, p)
		}
	}
	// 同日跨模块的相同改动只写一次，保留所有涉及的项目名称。
	var out []point
	shared := map[string]int{}
	for _, p := range points {
		if p.source == "git" && !p.human && utf8.RuneCountInString(p.text) >= 8 {
			key := p.text + "\x00" + p.detail + "\x00" + p.limit
			if at, ok := shared[key]; ok {
				out[at].project += "、" + p.project
				continue
			}
			shared[key] = len(out)
		}
		out = append(out, p)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].priority > out[j].priority })
	return out
}

func sentenceWithProject(p point) string {
	text := p.text
	if strings.Contains(text, p.project) {
		return text
	}
	if !p.human {
		if verb := verbStart.FindString(text); verb != "" && len(text) > len(verb) {
			rest := strings.TrimSpace(text[len(verb):])
			if !strings.HasPrefix(rest, "了") && !strings.HasPrefix(rest, "并") && !strings.HasPrefix(rest, "对") && !strings.HasPrefix(rest, "在") {
				project := p.project
				if strings.ContainsAny(project, " 、") || strings.IndexFunc(project, func(r rune) bool { return r < 128 }) >= 0 {
					project = " " + project + " "
				}
				if strings.Contains(project, "、") {
					project = strings.TrimRight(project, " ") + "的"
				}
				return verb + project + rest
			}
		}
	}
	return p.project + " · " + text
}

func digest(items []Item) string { return digestLimit(items, 200) }

func digestLimit(items []Item, budget int) string {
	points := dailyPoints(items)
	if len(points) == 0 {
		return ""
	}
	var chosen []point
	seen := map[string]bool{}
	// 优先覆盖每个项目和人工校订，之后用剩余篇幅补充其他事项。
	var secondary []point
	add := func(p point, required bool) {
		line := sentenceWithProject(p)
		if p.limit != "" && !strings.Contains(line, p.limit) {
			line += "。" + p.limit
		}
		cost := utf8.RuneCountInString(line) + 5
		if required || cost <= budget {
			p.text = line
			chosen = append(chosen, p)
			budget -= cost
		}
	}
	for _, p := range points {
		if p.human || !seen[p.project] {
			add(p, true)
			seen[p.project] = true
		} else {
			secondary = append(secondary, p)
		}
	}
	for _, p := range secondary {
		add(p, false)
	}
	for i, p := range chosen {
		if p.detail == "" || strings.Contains(p.text, p.detail) {
			continue
		}
		cost := utf8.RuneCountInString(p.detail) + 1
		if cost > budget {
			continue
		}
		line := p.text
		if p.limit != "" && strings.HasSuffix(line, "。"+p.limit) {
			line = strings.TrimSuffix(line, "。"+p.limit) + "。" + p.detail + "。" + p.limit
		} else {
			line += "。" + p.detail
		}
		chosen[i].text = line
		budget -= cost
	}
	// 已分配好篇幅后再按项目相邻排版，避免同一项目来回跳转。
	order := map[string]int{}
	for _, p := range chosen {
		if _, ok := order[p.project]; !ok {
			order[p.project] = len(order)
		}
	}
	sort.SliceStable(chosen, func(i, j int) bool { return order[chosen[i].project] < order[chosen[j].project] })
	var lines []string
	for i, p := range chosen {
		lines = append(lines, fmt.Sprintf("%d. %s。", i+1, useful(p.text)))
	}
	return strings.Join(lines, "\n")
}
