import test from 'node:test';
import assert from 'node:assert/strict';
import { buildSnapshotPageHtml } from '../src/shared/dashboard';

test('snapshot host page embeds workspace HTML in a sandboxed iframe without extension API access', () => {
  const html = buildSnapshotPageHtml({
    html: '<!doctype html><script>window.parent.acquireVsCodeApi()</script><p title="x">&amp;</p>',
    theme: 'dark',
  });
  assert.match(html, /<iframe[^>]+id="frame"/);
  assert.match(html, /sandbox="allow-scripts"/);
  assert.doesNotMatch(html, /allow-same-origin/);
  assert.doesNotMatch(html, /allow-top-navigation/);
  assert.doesNotMatch(html, /allow-popups/);
  assert.doesNotMatch(html, /allow-forms/);
  assert.match(html, /srcdoc="/);
  assert.match(html, /&lt;!doctype html&gt;&lt;script&gt;window.parent.acquireVsCodeApi\(\)&lt;\/script&gt;/);
  assert.match(html, /title=&quot;x&quot;&gt;&amp;amp;&lt;\/p&gt;/);
  assert.doesNotMatch(html.slice(html.indexOf('</iframe>')), /acquireVsCodeApi/);
  assert.match(html, /default-src &#39;none&#39;|default-src 'none'/);
  assert.match(html, /script-src 'unsafe-inline'/);
  assert.match(html, /base-uri 'none'/);
  assert.match(html, /form-action 'none'/);
  assert.doesNotMatch(html, /frame-ancestors/);
  assert.match(html, /data-snapshot-theme="dark"/);
  assert.match(html, /postMessage\(\{ type: 'icm-theme', theme: theme \}, '\*'\)/);

  const light = buildSnapshotPageHtml({ html: '<p>light</p>', theme: 'light' });
  assert.match(light, /data-snapshot-theme="light"/);
  assert.match(light, /var theme = "light"/);
});
