const URL_CREDENTIALS = /(\/\/[^/\s:@]+:)[^/\s@]+@/g;
const BEARER = /\b(Bearer)\s+[A-Za-z0-9._~+/=-]{8,}/gi;
const TOKEN_PREFIXES =
  /\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|xox[baprs]-[A-Za-z0-9-]{10,}|AKIA[0-9A-Z]{16}|sk-[A-Za-z0-9_-]{16,})\b/g;
const ENV_ASSIGNMENT =
  /(\b(?:password|passwd|pwd|secret|token|api[_-]?key|access[_-]?key|client[_-]?secret)\s*=\s*)(?:"[^"]*"|'[^']*'|[^\s'"]+)/gi;
const CLI_FLAG =
  /(--(?:password|passwd|token|secret|api-key|access-key|client-secret)(?:=|\s+))(?:"[^"]*"|'[^']*'|[^\s'"]+)/gi;
const JSON_FIELD =
  /("(?:password|passwd|token|secret|api[_-]?key|access[_-]?key|client[_-]?secret)"\s*:\s*)"[^"]*"/gi;

/**
 * Redact common credential shapes from command text before showing it in a
 * notification or proposing a lesson. Best effort only: never treat the result
 * as safe to commit without review.
 */
export function redactSensitiveText(text: string): string {
  return text
    .replace(URL_CREDENTIALS, '$1[redacted]@')
    .replace(BEARER, '$1 [redacted]')
    .replace(TOKEN_PREFIXES, '[redacted]')
    .replace(ENV_ASSIGNMENT, '$1[redacted]')
    .replace(CLI_FLAG, '$1[redacted]')
    .replace(JSON_FIELD, '$1"[redacted]"');
}
