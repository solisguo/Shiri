package main

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func exampleEntry(source, name, text string, lines ...string) Item {
	return Item{Included: true, Day: "2025-01-02", Source: source, Project: name, Subject: text, Original: text, Evidence: Evidence{Lines: lines}}
}

func TestWeeklyEvidence(t *testing.T) {
	session := exampleEntry("codex", "协作平台", "查找列表字段。接口 POST /internal/records/page 现在会返回",
		"09:30  后端已修改完成，前端未改动。接口 POST /internal/records/page 现在会返回",
		"10:20  已提交并推送至 origin/main，提交编号 01abcdef。提交说明：fix: 补齐查询列表的来源名称")
	session.Evidence.Title = "查找列表字段"
	git := exampleEntry("git", "协作平台", "fix(query): 补齐查询列表的来源名称", "按当前页批量查询并回填名称，查不到时保留空值", "追加跨项目边界检查")
	git.Evidence.Ref = "01abcdefaabbccff"
	docs := exampleEntry("codex", "协作平台", "调整统计口径",
		"09:00  第 32 题已确认。下一题",
		"09:05  已完成统计设计文档修订。12 组查询通过离线解析检查。尚未部署。",
		"09:06  请确认下一题？")
	docs.Evidence.Title = "调整统计口径"
	repeated := exampleEntry("git", "协作平台", "补齐查询列表的来源名称")
	hidden := exampleEntry("manual", "其他", "不应入稿")
	hidden.Included = false
	list := []Item{git, repeated, session, docs, hidden, exampleEntry("git", "协作平台", "回复字段长度修复")}
	body := digest(list)
	for _, s := range []string{"补齐", "批量查询并回填名称", "统计设计文档", "12 组查询通过离线解析检查", "尚未部署", "回复字段长度问题"} {
		if !strings.Contains(body, s) {
			t.Errorf("未保留 %q\n%s", s, body)
		}
	}
	for _, s := range []string{"POST", "origin/", "01abcdef", "fix:", "现在会返回", "第 32 题", "不应入稿", "…", "下一题", "查找列表字段"} {
		if strings.Contains(body, s) {
			t.Errorf("残留 %q\n%s", s, body)
		}
	}
	if strings.Count(body, "来源名称") != 1 {
		t.Error(body)
	}
	if !strings.Contains(digestLimit(list, 36), "尚未部署") {
		t.Fatal("篇幅收缩丢失限制条件", digestLimit(list, 36))
	}
}
func TestManuallyCorrectedSourceWins(t *testing.T) {
	record := exampleEntry("codex", "方案", "已经上线", "15:02  已完成所有工作并且在生产发布")
	record.Subject = "只讨论了数据映射，等待业务确认。"
	body := digest([]Item{record, exampleEntry("manual", "复核", "完成格式核对")})
	if !strings.Contains(body, "等待业务确认") || strings.Contains(body, "发布") || strings.Contains(body, "上线") {
		t.Fatal(body)
	}
}
func TestCommitDetailsRedaction(t *testing.T) {
	lines := commitDetails("1. 批量读取本页需要的项目，缺失时保留空值;\n2. 相关 18 项用例通过，尚未发布;\nSigned-off-by: Name <user@example.org>\n\x60\x60\x60\n绝不采集代码块\n\x60\x60\x60\npassword: topsecret\n请检查 https://local.example/path\nC:\\Users\\test\\file.txt\n")
	expected := []string{"批量读取本页需要的项目，缺失时保留空值", "相关 18 项用例通过，尚未发布"}
	if !slices.Equal(lines, expected) {
		t.Fatal(lines)
	}
}
func TestTasksRemainDistinct(t *testing.T) {
	for _, pair := range [][2]string{
		{"调整报表生成任务的导入权限", "调整报表生成任务的导出权限"},
		{"本期调整用户查询性能限制为 100 项", "本期调整用户查询性能限制为 200 项"},
		{"支持报表内容自动更新", "不支持报表内容自动更新"},
		{"新增对历史工作记录的跨项目分析", "撤销新增对历史工作记录的跨项目分析"},
	} {
		if sameTask(point{text: pair[0]}, point{text: pair[1]}) {
			t.Error(pair)
		}
	}
	shared := []Item{exampleEntry("git", "前台", "修复历史记录的下载链接错误"), exampleEntry("git", "后台", "修复历史记录的下载链接错误")}
	if text := digest(shared); strings.Count(text, "下载链接错误") != 1 || !strings.Contains(text, "前台、后台") {
		t.Error(text)
	}
}
func TestNonResultsAndFutureDays(t *testing.T) {
	day := "2025-01-02"
	f, to, _ := bounds("week", day)
	it := exampleEntry("codex", "项目", "工作会话", "08:21  本轮已结束，未提取到适合汇报的语句")
	r := generate("week", f, to, []Item{it}, nil)
	if r.Body != "" || !slices.Equal(r.Review, []string{day}) || r.Count != 1 {
		t.Fatal(r)
	}
	future := time.Now().In(zone).AddDate(0, 0, 7).Format(layout)
	f, to, _ = bounds("week", future)
	it.Day = future
	it.Subject = "未发生的数据"
	r = generate("week", f, to, []Item{it}, nil)
	if r.Body != "" || r.Count != 0 || len(r.Missing) != 0 {
		t.Fatal(r)
	}
}
func TestCodexUnfinishedIsNotDelivery(t *testing.T) {
	it := exampleEntry("codex", "资料", "完成资料发布", "10:20  我会完成资料发布。请确认下一题？")
	it.Evidence.Title = "完成资料发布"
	if s := digest([]Item{it}); s != "" {
		t.Fatal(s)
	}
	pending := exampleEntry("codex", "测试", "梳理查询需求", "09:55  重新梳理后，目前需要与业务确认的有 7 项，其中权限 2 项、查询 5 项。")
	pending.Evidence.Title = "梳理查询需求"
	if s := digest([]Item{pending}); !strings.Contains(s, "仍需与业务确认 7 项") || strings.Contains(s, "已确认") {
		t.Fatal(s)
	}
}
