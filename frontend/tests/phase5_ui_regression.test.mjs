import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const frontendRoot = path.resolve(__dirname, '..');

function walkSvelteFiles(dir) {
  const results = [];
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      results.push(...walkSvelteFiles(full));
    } else if (entry.name.endsWith('.svelte')) {
      results.push(full);
    }
  }
  return results;
}

test('viewport meta tag allows pinch-to-zoom (no user-scalable=no)', () => {
  const html = fs.readFileSync(path.join(frontendRoot, 'index.html'), 'utf8');
  assert.doesNotMatch(html, /user-scalable\s*=\s*no/i);
  assert.doesNotMatch(html, /maximum-scale\s*=\s*1(\.0)?/i);
});

test('app.css includes focus-visible and unified form primitives', () => {
  const css = fs.readFileSync(path.join(frontendRoot, 'src', 'app.css'), 'utf8');
  assert.match(css, /:focus-visible/);
  assert.match(css, /\.cwa-input/);
  assert.match(css, /\.cwa-select/);
});

test('no dead Bootstrap glyphicon or form-control classes remain in Svelte components', () => {
  const files = walkSvelteFiles(path.join(frontendRoot, 'src'));
  for (const file of files) {
    const content = fs.readFileSync(file, 'utf8');
    assert.doesNotMatch(content, /\bglyphicon\b/, `Found dead glyphicon in ${file}`);
    assert.doesNotMatch(content, /\bform-control\b/, `Found dead form-control in ${file}`);
  }
});

test('focusTrap.js exports focusTrap action', async () => {
  const mod = await import('../src/lib/focusTrap.js');
  assert.equal(typeof mod.focusTrap, 'function');
});
