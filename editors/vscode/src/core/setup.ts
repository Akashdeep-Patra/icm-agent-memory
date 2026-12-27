/** Workspace state key: the one-time full setup prompt was shown for this workspace. */
export const FULL_SETUP_PROMPT_KEY = 'icm.fullSetupPrompted';

export type FullSetupPromptReason =
  | 'untrusted'
  | 'prompt-disabled'
  | 'no-folder'
  | 'cli-found'
  | 'invalid-config'
  | 'already-prompted'
  | 'running'
  | 'cli-missing';

export interface FullSetupPromptInput {
  trusted: boolean;
  enabled?: boolean;
  root: string | null;
  cliFound: boolean;
  cliSource?: string | null;
  alreadyPrompted: boolean;
  running?: boolean;
}

/**
 * Decide whether the extension should show the one-time full setup prompt.
 * A configured path that is missing is an explicit user error, so never prompt
 * to download over it. The prompt also never appears without a trusted folder.
 */
export function fullSetupPromptDecision(input: FullSetupPromptInput): { prompt: boolean; reason: FullSetupPromptReason } {
  if (!input.trusted) return { prompt: false, reason: 'untrusted' };
  if (input.enabled === false) return { prompt: false, reason: 'prompt-disabled' };
  if (!input.root) return { prompt: false, reason: 'no-folder' };
  if (input.cliFound) return { prompt: false, reason: 'cli-found' };
  if (input.cliSource === 'config') return { prompt: false, reason: 'invalid-config' };
  if (input.alreadyPrompted) return { prompt: false, reason: 'already-prompted' };
  if (input.running) return { prompt: false, reason: 'running' };
  return { prompt: true, reason: 'cli-missing' };
}

export type FullSetupStartReason =
  | 'ok'
  | 'untrusted'
  | 'no-folder'
  | 'invalid-config'
  | 'running'
  | 'cli-found';

export interface FullSetupStartInput {
  trusted: boolean;
  root: string | null;
  cliFound: boolean;
  configuredMissing: boolean;
  running: boolean;
}

/** Check the guardrails before the full setup flow asks for consent or uses the network. */
export function fullSetupStartDecision(input: FullSetupStartInput): { ok: boolean; reason: FullSetupStartReason } {
  if (!input.trusted) return { ok: false, reason: 'untrusted' };
  if (!input.root) return { ok: false, reason: 'no-folder' };
  if (input.configuredMissing) return { ok: false, reason: 'invalid-config' };
  if (input.running) return { ok: false, reason: 'running' };
  if (input.cliFound) return { ok: false, reason: 'cli-found' };
  return { ok: true, reason: 'ok' };
}

export interface FullSetupConsentInput {
  root: string;
  initialized: boolean;
  platform: string;
  arch: string;
  version: string;
  managedDir: string;
}

/** Modal text shown before the extension downloads anything or writes repo files. */
export function fullSetupConsentMessage(input: FullSetupConsentInput): string {
  const release =
    !input.version || input.version === 'latest' ? 'the latest stable CLI release' : `CLI release ${input.version}`;
  const goal = input.initialized
    ? `Install the icm CLI and finish setup for ${input.root}?`
    : `Install the icm CLI and set up ${input.root}?`;
  return (
    `ICM Agent Memory needs the icm CLI. ${goal}\n\n` +
    `It downloads ${release} for ${input.platform}/${input.arch} from GitHub Releases, ` +
    `verifies it against SHA256SUMS (64 MiB limit), and installs it to ${input.managedDir}. ` +
    `Then it runs icm init --harness auto, connects one agent, and runs icm doctor. ` +
    `Existing files are never overwritten. Choose Install CLI Only to skip repository setup.`
  );
}
