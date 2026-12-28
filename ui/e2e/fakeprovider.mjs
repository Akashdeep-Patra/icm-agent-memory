// Fake AI provider for deterministic UI E2E tests. It never uses the network.
// It prints the --reply value, saves the prompt to --save-prompt, and writes a
// marker to --marker so the test can prove the provider ran.
import fs from 'node:fs';

const args = process.argv.slice(2);
let reply = 'OK';
let savePrompt = '';
let marker = '';
for (let i = 0; i < args.length; i++) {
  if (args[i] === '--reply') reply = args[++i] ?? '';
  else if (args[i] === '--save-prompt') savePrompt = args[++i] ?? '';
  else if (args[i] === '--marker') marker = args[++i] ?? '';
}
let prompt = '';
try {
  prompt = fs.readFileSync(0, 'utf8');
} catch {
  // stdin may be empty for a connectivity test
}
if (savePrompt) fs.writeFileSync(savePrompt, prompt);
if (marker) fs.writeFileSync(marker, reply);
process.stdout.write(reply);
