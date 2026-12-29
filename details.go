package main

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	commitTrailer = regexp.MustCompile(`(?i)^(?:[a-z-]+-by|change-id|see-also|refs?|cherry picked from commit|test plan)[:： ]`)
	codeLine      = regexp.MustCompile(`(?i)^(?:diff --git |@@ |[+\-]{3} |[{}<]|(?:select|alter|create|drop|delete|insert|update)\s|(?:func|import|public|private|class|package) )`)
	techRef       = regexp.MustCompile(`(?i)(?:\b(?:get|patch|post|put|delete) /|(?:/[^\s/,，。；]+){2,}|\b[0-9a-f]{7,40}\b|origin/|\.(?:java|tsx?|jsx?|go|vue|sql|md)\b|[a-zA-Z]+[._][a-zA-Z0-9]+[._#][a-zA-Z0-9]+)`)
)

// 按完整提交正文分句。只留适合复核的文字，跳过脚注、代码块和被脱敏的内容。
func commitDetails(body string) []string {
	var lines []string
	inCode := false
	for _, raw := range strings.Split(body, "\n") {
		s := strings.TrimSpace(raw)
		if strings.HasPrefix(s, "```") || strings.HasPrefix(s, "~~~") {
			inCode = !inCode
			continue
		}
		if inCode || s == "" || strings.HasPrefix(s, "|") || commitTrailer.MatchString(s) || codeLine.MatchString(s) || secrets.MatchString(s) {
			continue
		}
		for _, sentence := range sentences(clean(s)) {
			if len(lines) >= 12 {
				return lines
			}
			sentence = useful(skip.ReplaceAllString(sentence, ""))
			n := utf8.RuneCountInString(sentence)
			if n < 5 || n > 180 || techRef.MatchString(sentence) || strings.Contains(sentence, "已隐") || codeLine.MatchString(sentence) || commitTrailer.MatchString(sentence) || strings.ContainsAny(sentence, "{}=?？") {
				continue
			}
			lines = append(lines, sentence)
		}
	}
	return lines
}

func sentences(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune("。；;！\n", r) })
}
