import test from 'node:test';
import assert from 'node:assert/strict';
import { redactSensitiveText } from '../src/core/redaction';

test('redactSensitiveText hides common credential shapes in failed commands', () => {
  const cases: Array<[string, string[]]> = [
    ['curl https://user:supersecret@example.com/repo.git', ['supersecret']],
    ['curl -H "Authorization: Bearer abcdef1234567890" https://api.example.com', ['abcdef1234567890']],
    ['export GITHUB_TOKEN=ghp_1234567890abcdefghijklmnopqrstuv', ['ghp_1234567890abcdefghijklmnopqrstuv']],
    ['npm run deploy --token=shhh-secret-value', ['shhh-secret-value']],
    ['node app.js --password hunter2', ['hunter2']],
    ['curl -d \'{"api_key":"my-secret-key"}\' https://api.example.com', ['my-secret-key']],
    ['aws s3 ls with AKIAABCDEFGHIJKLMNOP', ['AKIAABCDEFGHIJKLMNOP']],
    ['echo PASSWORD="my pass"', ['my pass']],
  ];
  for (const [input, secrets] of cases) {
    const out = redactSensitiveText(input);
    assert.match(out, /\[redacted\]/, input);
    for (const secret of secrets) {
      assert.equal(out.includes(secret), false, `${input} -> ${out}`);
    }
  }
});

test('redactSensitiveText leaves ordinary commands readable', () => {
  assert.equal(redactSensitiveText('go test ./... -run TestAPI'), 'go test ./... -run TestAPI');
  assert.equal(redactSensitiveText('git commit -m "fix token parser"'), 'git commit -m "fix token parser"');
});
