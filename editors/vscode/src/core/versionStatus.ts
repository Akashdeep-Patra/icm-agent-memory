import type { CliVersionRelation, VersionStatus } from '../shared/protocol';
import { compareSemver, isComparableVersion } from './verify';

/** Remove a leading v/V and an extension-v prefix for display and comparison. */
export function cleanVersion(value: string | undefined): string {
  return (value ?? '').trim().replace(/^extension-v/i, '').replace(/^[vV]/, '');
}

export interface VersionStatusInput {
  extensionVersion: string;
  /** CLI release this extension was tested with. Newer CLIs stay compatible. */
  testedCliVersion: string;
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
 * Describe how the selected CLI relates to this extension.
 *
 * Extension and CLI releases are independent. Compatibility is a range: any
 * CLI at or above `minCliVersion` works. `testedCliVersion` is only the latest
 * release this extension was tested with, so a newer CLI is never a mismatch
 * that requires an extension update. CLI and extension updates are reported
 * separately.
 */
export function evaluateVersionStatus(input: VersionStatusInput): VersionStatus {
  const extensionVersion = cleanVersion(input.extensionVersion);
  const testedCliVersion = cleanVersion(input.testedCliVersion);
  const minCliVersion = cleanVersion(input.minCliVersion);
  const cliVersion = input.cliVersion ? cleanVersion(input.cliVersion) : undefined;
  const latestCliVersion = input.latestCliVersion ? cleanVersion(input.latestCliVersion) : undefined;
  const latestExtensionVersion = input.latestExtensionVersion ? cleanVersion(input.latestExtensionVersion) : undefined;
  const cliFound = input.cliFound ?? Boolean(cliVersion);
  const currentComparable = Boolean(cliVersion && isComparableVersion(cliVersion));
  const testedComparable = isComparableVersion(testedCliVersion);
  const minComparable = isComparableVersion(minCliVersion);
  const latestComparable = Boolean(latestCliVersion && isComparableVersion(latestCliVersion));

  let relation: CliVersionRelation = 'missing';
  if (cliFound) {
    if (!currentComparable) relation = 'unknown';
    else if (testedComparable) {
      const cmp = compareSemver(cliVersion as string, testedCliVersion);
      relation = cmp < 0 ? 'older' : cmp > 0 ? 'newer' : 'match';
    } else relation = 'unknown';
  }

  const incompatible =
    currentComparable && minComparable && compareSemver(cliVersion as string, minCliVersion) < 0;

  // The extension can always update the CLI on its own, regardless of source
  // or whether the CLI is older or newer than the tested version.
  let cliUpdateTarget: string | undefined;
  if (currentComparable && latestComparable && compareSemver(cliVersion as string, latestCliVersion as string) < 0) {
    cliUpdateTarget = `v${latestCliVersion}`;
  }
  const cliUpdateAvailable = Boolean(cliUpdateTarget);

  const extensionUpdateAvailable = Boolean(
    isComparableVersion(extensionVersion) &&
      latestExtensionVersion &&
      isComparableVersion(latestExtensionVersion) &&
      compareSemver(extensionVersion, latestExtensionVersion) < 0,
  );

  // A bundled CLI is a fallback. Installing into the managed folder makes the
  // update active without touching the bundled copy. Only an explicit icm.path
  // is left to the user because it always wins over the managed copy.
  const canAutoUpdateCli = Boolean(
    cliFound &&
      currentComparable &&
      ['managed', 'path', 'common', 'bundled'].includes(String(input.cliSource ?? '')),
  );

  const messages: string[] = [];
  if (!cliFound) {
    messages.push(
      `CLI not found. This extension is tested with CLI v${testedCliVersion} and needs v${minCliVersion} or newer.`,
    );
  } else if (relation === 'unknown') {
    messages.push(
      `CLI version ${input.cliVersion ?? 'unknown'} is not a comparable release. This extension is tested with CLI v${testedCliVersion} and needs v${minCliVersion} or newer.`,
    );
  } else if (relation === 'older') {
    messages.push(
      incompatible
        ? `CLI v${cliVersion} is older than the minimum supported CLI v${minCliVersion}.`
        : `CLI v${cliVersion} is older than the tested CLI v${testedCliVersion} for extension v${extensionVersion}. It is still supported.`,
    );
    if (latestComparable && currentComparable && compareSemver(latestCliVersion as string, cliVersion as string) > 0) {
      messages.push(`Latest CLI release is v${latestCliVersion}.`);
    }
  } else if (relation === 'newer') {
    messages.push(
      `CLI v${cliVersion} is newer than the tested CLI v${testedCliVersion} for extension v${extensionVersion}. It is still supported.`,
    );
  }
  if (extensionUpdateAvailable) {
    messages.push(`Extension v${latestExtensionVersion} is available; you have v${extensionVersion}.`);
  }
  if (input.error) messages.push(`Update check failed: ${input.error}`);

  return {
    extensionVersion,
    testedCliVersion,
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
