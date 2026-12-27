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

function escapeAttr(value: string): string {
  return value
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/\r/g, '&#13;')
    .replace(/\n/g, '&#10;');
}

const SNAPSHOT_STYLE = `
:root { color-scheme: light dark; }
* { box-sizing: border-box; }
html, body { margin: 0; padding: 0; height: 100%; background: var(--vscode-editor-background, #161513); }
iframe { width: 100%; height: 100vh; border: 0; display: block; background: var(--vscode-editor-background, #161513); }
`;

/**
 * Host page for a workspace graph snapshot. The workspace HTML is embedded with
 * srcdoc inside a sandboxed iframe with scripts only: no allow-same-origin, no
 * extension API (acquireVsCodeApi), no top navigation, and no parent DOM
 * access. The iframe gets no URL fetch, so VS Code resource handlers are not
 * needed and the snapshot stays isolated.
 */
export function buildSnapshotPageHtml(input: {
  html: string;
  theme: 'light' | 'dark';
}): string {
  const csp =
    "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; " +
    "img-src data:; font-src data:; frame-src 'self' about:; base-uri 'none'; form-action 'none';";
  const theme = input.theme === 'light' ? 'light' : 'dark';
  return `<!doctype html>
<html lang="en"><head><meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="${escapeAttr(csp)}">
<meta name="viewport" content="width=device-width, initial-scale=1">
<style>${SNAPSHOT_STYLE}</style></head>
<body data-snapshot-theme="${theme}">
<iframe id="frame" title="ICM graph snapshot" sandbox="allow-scripts" referrerpolicy="no-referrer" srcdoc="${escapeAttr(input.html)}"></iframe>
<script>
  (function () {
    var frame = document.getElementById('frame');
    var theme = ${JSON.stringify(theme)};
    function postTheme() {
      try {
        if (frame && frame.contentWindow) frame.contentWindow.postMessage({ type: 'icm-theme', theme: theme }, '*');
      } catch (e) {}
    }
    frame.addEventListener('load', postTheme);
    postTheme();
  })();
</script>
</body></html>`;
}
