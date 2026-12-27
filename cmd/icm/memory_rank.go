package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

type lessonRecord struct {
	line   string
	text   string
	stage  string
	ts     time.Time
	hasTS  bool
	pinned bool
	order  int
}

var lessonQueryStopWords = map[string]bool{
	"a": true, "an": true, "and": true, "are": true, "as": true, "at": true,
	"be": true, "by": true, "can": true, "do": true, "does": true, "for": true,
	"from": true, "how": true, "in": true, "is": true, "it": true, "of": true,
	"on": true, "or": true, "should": true, "that": true, "the": true, "this": true,
	"to": true, "use": true, "using": true, "what": true, "when": true, "where": true,
	"which": true, "with": true, "need": true, "about": true,
}

// isLowSignalLesson finds test and starter placeholders. These lines are kept
// as plain files, but retrieval ranks them below real engineering lessons.
func isLowSignalLesson(text string) bool {
	lower := strings.ToLower(strings.TrimSpace(text))
	if lower == "" {
		return true
	}
	markers := []string{
		"practice test lesson",
		"dummy lesson",
		"test lesson from real run",
		"read icm 01-problem: defined goal",
		"read icm 02-planning: chose numbered folder approach",
	}
	for _, marker := range markers {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func parseLessonRecords(content string) []lessonRecord {
	var out []lessonRecord
	for i, line := range strings.Split(content, "\n") {
		text, stage, ok := parseLessonLine(line)
		if !ok {
			continue
		}
		rec := lessonRecord{
			line:   line,
			text:   strings.TrimSpace(text),
			stage:  stage,
			pinned: reLessonPinned.MatchString(text),
			order:  i,
		}
		// Format: - [YYYY-MM-DD HH:MM:SS] ...
		if len(line) >= 23 && strings.HasPrefix(line, "- [") {
			if ts, err := time.ParseInLocation("2006-01-02 15:04:05", line[3:22], time.Local); err == nil {
				rec.ts = ts
				rec.hasTS = true
			}
		}
		out = append(out, rec)
	}
	return out
}

func lessonQueryTokens(query string) []string {
	var out []string
	seen := map[string]bool{}
	for _, tok := range graphTokenize(query) {
		if len(tok) < 2 || lessonQueryStopWords[tok] || seen[tok] {
			continue
		}
		seen[tok] = true
		out = append(out, tok)
	}
	return out
}

type lessonMatch struct {
	rec   lessonRecord
	score float64
}

// rankLessons returns query-relevant lessons. Pinned and recent lessons only
// get a small tie-break boost, so an unrelated pinned lesson cannot crowd out
// an accurate match.
func rankLessons(records []lessonRecord, query string, limit int, now time.Time) []lessonMatch {
	q := strings.ToLower(strings.TrimSpace(query))
	qTokens := lessonQueryTokens(query)
	if q == "" || len(qTokens) == 0 {
		return nil
	}
	var matches []lessonMatch
	for _, rec := range records {
		if isLowSignalLesson(rec.text) {
			continue
		}
		haystack := strings.ToLower(rec.text + " " + rec.stage)
		overlap := 0
		for _, tok := range qTokens {
			if strings.Contains(haystack, tok) {
				overlap++
			}
		}
		if overlap == 0 {
			continue
		}
		score := float64(overlap) * 10
		if strings.Contains(haystack, q) {
			score += 8
		}
		if rec.pinned {
			score += 1.5
		}
		if rec.hasTS && !now.Before(rec.ts) {
			ageDays := now.Sub(rec.ts).Hours() / 24
			if bonus := 4 - ageDays*0.2; bonus > 0 {
				score += bonus
			}
		}
		if lessonImportance(rec.text, 0) > 0 {
			score += 1
		}
		matches = append(matches, lessonMatch{rec: rec, score: score})
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score > matches[j].score
		}
		if matches[i].rec.hasTS != matches[j].rec.hasTS {
			return matches[i].rec.hasTS
		}
		if !matches[i].rec.ts.Equal(matches[j].rec.ts) {
			return matches[i].rec.ts.After(matches[j].rec.ts)
		}
		return matches[i].rec.order < matches[j].rec.order
	})
	if limit > 0 && len(matches) > limit {
		matches = matches[:limit]
	}
	return matches
}

// selectLessonsText renders lessons for recall. With no query it keeps the
// historical full-file output. With a query it returns ranked matches and
// respects an optional approximate token budget (chars/4).
func (a *app) selectLessonsText(root, query string, limit, budget int) (string, int, int) {
	data, err := a.fs.ReadFile(lessonsPath(root))
	if err != nil {
		return "(no lessons yet)\n", 0, graphApproxTokens("(no lessons yet)\n")
	}
	content := string(data)
	q := strings.TrimSpace(query)
	if q == "" {
		out := content
		if !strings.HasSuffix(out, "\n") {
			out += "\n"
		}
		if budget > 0 && graphApproxTokens(out) > budget {
			lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
			var kept []string
			used := 0
			for _, line := range lines {
				t := graphApproxTokens(line + "\n")
				if used+t > budget {
					break
				}
				kept = append(kept, line)
				used += t
			}
			out = strings.Join(kept, "\n")
			if out != "" {
				out += "\n"
			}
		}
		count := len(parseLessonRecords(out))
		return out, count, graphApproxTokens(out)
	}
	records := parseLessonRecords(content)
	if limit <= 0 {
		limit = 10
	}
	matches := rankLessons(records, q, limit, a.now())
	header := fmt.Sprintf("# Lessons matching %q (%d)\n", q, len(matches))
	if len(matches) == 0 {
		msg := header + "(no relevant lessons; save one with 'icm remember \"text\" <stage>')\n"
		return msg, 0, graphApproxTokens(msg)
	}
	var b strings.Builder
	b.WriteString(header)
	used := graphApproxTokens(header)
	count := 0
	for _, m := range matches {
		line := m.rec.line + "\n"
		t := graphApproxTokens(line)
		if budget > 0 && count > 0 && used+t > budget {
			break
		}
		b.WriteString(line)
		used += t
		count++
		if budget > 0 && used >= budget {
			break
		}
	}
	out := b.String()
	return out, count, graphApproxTokens(out)
}

func parseRecallArgs(args []string) (query string, limit, budget int, err error) {
	limit = 10
	var pos []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--help" || arg == "-h":
			return "", 0, 0, fmt.Errorf("help")
		case arg == "--query" && i+1 < len(args):
			query = args[i+1]
			i++
		case strings.HasPrefix(arg, "--query="):
			query = strings.TrimPrefix(arg, "--query=")
		case arg == "--limit" && i+1 < len(args):
			v, e := strconv.Atoi(args[i+1])
			if e != nil || v <= 0 {
				return "", 0, 0, fmt.Errorf("--limit must be a positive integer")
			}
			limit = v
			i++
		case strings.HasPrefix(arg, "--limit="):
			v, e := strconv.Atoi(strings.TrimPrefix(arg, "--limit="))
			if e != nil || v <= 0 {
				return "", 0, 0, fmt.Errorf("--limit must be a positive integer")
			}
			limit = v
		case arg == "--budget" && i+1 < len(args):
			v, e := strconv.Atoi(args[i+1])
			if e != nil || v <= 0 {
				return "", 0, 0, fmt.Errorf("--budget must be a positive integer")
			}
			budget = v
			i++
		case strings.HasPrefix(arg, "--budget="):
			v, e := strconv.Atoi(strings.TrimPrefix(arg, "--budget="))
			if e != nil || v <= 0 {
				return "", 0, 0, fmt.Errorf("--budget must be a positive integer")
			}
			budget = v
		case strings.HasPrefix(arg, "-"):
			return "", 0, 0, fmt.Errorf("unknown flag: %s", arg)
		default:
			pos = append(pos, arg)
		}
	}
	if query == "" && len(pos) > 0 {
		query = strings.Join(pos, " ")
	}
	return query, limit, budget, nil
}
