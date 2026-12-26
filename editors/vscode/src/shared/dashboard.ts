/** Loopback host names accepted by the local dashboard server. */
export function isLoopbackHost(host: string): boolean {
  const h = host.trim().replace(/^\[|\]$/g, '').toLowerCase();
  return h === '127.0.0.1' || h === 'localhost' || h === '::1';
}

/**
 * Arguments for `icm graph serve` used by the live graph panel.
 * `allowHost` is the host of the editor's port-forwarded URL when the editor
 * runs remotely, so the dashboard accepts requests that keep that Host header.
 */
export function buildLiveServeArgs(port: number, allowHost?: string): string[] {
  const args = ['graph', 'serve', '.', '--port', String(port)];
  const host = (allowHost ?? '').trim().toLowerCase();
  if (host && !isLoopbackHost(host)) args.push('--allow-host', host);
  return args;
}
