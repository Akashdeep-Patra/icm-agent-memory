import type { CliVersionRelation, VersionStatus } from '../shared/protocol';
import { compareSemver, isComparableVersion } from './verify';

/** Remove a leading v/V and an extension-v prefix for display and comparison. */
export function cleanVersion(value: string | undefined): string {
  return (value ?? '').trim().replace(/^extension-v/i, '').replace(/^[vV]/, '');
}

export interface VersionStatusInput {
  extensionVersion: string;
  expectedCliVersion: string;
  minCliVersion: string;
  cliFound?: boolean;
  cliVersion?: string;
  cliSource?: string | null;
  latestCliVersion?: string;
  latestExtensionVersion?: string;
  checkedAt?: string;
  error?: string;
}

/**
 * Describe how the selected CLI relates to this extension. The extension and
 * CLI have independent version numbers, so the extension compares the CLI with
 * the CLI release it expects, not with its own version.
 */
export function evaluateVersionStatus(input: VersionStatusInput): VersionStatus {
  const extensionVersion = cleanVersion(input.extensionVersion);
  const expectedCliVersion = cleanVersion(input.expectedCliVersion);
  const minCliVersion = cleanVersion(input.minCliVersion);
  const cliVersion = input.cliVersion ? cleanVersion(input.cliVersion) : undefined;
  const latestCliVersion = input.latestCliVersion ? cleanVersion(input.latestCliVersion) : undefined;
  const latestExtensionVersion = input.latestExtensionVersion ? cleanVersion(input.latestExtensionVersion) : undefined;
  const cliFound = input.cliFound ?? Boolean(cliVersion);
  const currentComparable = Boolean(cliVersion && isComparableVersion(cliVersion));
  const expectedComparable = isComparableVersion(expectedCliVersion);
  const minComparable = isComparableVersion(minCliVersion);
  const latestComparable = Boolean(latestCliVersion && isComparableVersion(latestCliVersion));

  let relation: CliVersionRelation = 'missing';
  if (cliFound) {
    if (!currentComparable) relation = 'unknown';
    else if (expectedComparable) {
      const cmp = compareSemver(cliVersion as string, expectedCliVersion);
      relation = cmp < 0 ? 'older' : cmp > 0 ? 'newer' : 'match';
    } else relation = 'unknown';
  }

  const incompatible =
    currentComparable && minComparable && compareSemver(cliVersion as string, minCliVersion) < 0;

  let cliUpdateTarget: string | undefined;
  if (currentComparable) {
    if (expectedComparable && compareSemver(cliVersion as string, expectedCliVersion) < 0) {
      cliUpdateTarget = `v${expectedCliVersion}`;
    } else if (latestComparable && compareSemver(cliVersion as string, latestCliVersion as string) < 0) {
      cliUpdateTarget = `v${latestCliVersion}`;
    }
  }
  const cliUpdateAvailable = Boolean(cliUpdateTarget);

  const extensionUpdateAvailable = Boolean(
    isComparableVersion(extensionVersion) &&
      latestExtensionVersion &&
      isComparableVersion(latestExtensionVersion) &&
      compareSemver(extensionVersion, latestExtensionVersion) < 0,
  );

  const canAutoUpdateCli = Boolean(
    cliFound && currentComparable && ['managed', 'path', 'common'].includes(String(input.cliSource ?? '')),
  );

  const messages: string[] = [];
  if (!cliFound) {
    messages.push(`CLI not found. This extension expects CLI v${expectedCliVersion}.`);
  } else if (relation === 'unknown') {
    messages.push(`CLI version ${input.cliVersion ?? 'unknown'} is not a comparable release. This extension expects CLI v${expectedCliVersion}.`);
  } else if (relation === 'older') {
    messages.push(
      incompatible
        ? `CLI v${cliVersion} is older than the minimum supported CLI v${minCliVersion}.`
        : `CLI v${cliVersion} is older than the CLI v${expectedCliVersion} expected by extension v${extensionVersion}.`,
    );
    if (latestCliVersion && latestCliVersion !== expectedCliVersion) {
      messages.push(`Latest CLI release is v${latestCliVersion}.`);
    }
  } else if (relation === 'newer') {
    messages.push(
      `CLI v${cliVersion} is newer than the CLI v${expectedCliVersion} expected by extension v${extensionVersion}. Update the extension.`,
    );
  }
  if (extensionUpdateAvailable) {
    messages.push(`Extension v${latestExtensionVersion} is available; you have v${extensionVersion}.`);
  }
  if (input.error) messages.push(`Update check failed: ${input.error}`);

  return {
    extensionVersion,
    expectedCliVersion,
    minCliVersion,
    cliVersion,
    latestCliVersion,
    latestExtensionVersion,
    cliFound,
    relation,
    incompatible,
    cliUpdateAvailable,
    cliUpdateTarget,
    extensionUpdateAvailable,
    canAutoUpdateCli,
    messages,
    checkedAt: input.checkedAt,
    error: input.error,
  };
}
