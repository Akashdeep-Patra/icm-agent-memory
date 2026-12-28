package main

import "regexp"

// Secret scrubber for transcripts and proposed memory text. Patterns cover
// common credential shapes. Everything matched is replaced with [REDACTED].
var aiSecretPatterns = []struct {
	re   *regexp.Regexp
	repl string
}{
	{regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?-----END [A-Z ]*PRIVATE KEY-----`), "[REDACTED PRIVATE KEY]"},
	{regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`), "[REDACTED]"},
	{regexp.MustCompile(`\b(?:ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{20,}\b`), "[REDACTED]"},
	{regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{20,}\b`), "[REDACTED]"},
	{regexp.MustCompile(`\bsk-(?:ant-)?[A-Za-z0-9_-]{16,}\b`), "[REDACTED]"},
	{regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{30,}\b`), "[REDACTED]"},
	{regexp.MustCompile(`(?i)\b(xox[baprs]-[A-Za-z0-9-]{10,})\b`), "[REDACTED]"},
	{regexp.MustCompile(`(?i)\b(bearer)\s+[A-Za-z0-9._~+/=-]{12,}`), "$1 [REDACTED]"},
	{regexp.MustCompile(`(?i)\b([a-z][a-z0-9+.-]*://[^/\s:@]+):([^/\s@]+)@`), "$1:[REDACTED]@"},
	{regexp.MustCompile(`(?i)\b([A-Z0-9_]*(?:API_KEY|SECRET|TOKEN|PASSWORD|PASSWD|PRIVATE_KEY)[A-Z0-9_]*)\s*[:=]\s*["']?[^\s"']{6,}["']?`), "$1=[REDACTED]"},
}

// scrubAISecrets removes credential shapes from text before it leaves the
// computer or is saved as a record.
func scrubAISecrets(text string) string {
	out := text
	for _, p := range aiSecretPatterns {
		out = p.re.ReplaceAllString(out, p.repl)
	}
	return out
}
