import test from 'node:test';
import assert from 'node:assert/strict';
import { sanitizeSnippet } from '../src/lib/sanitize.js';

test('sanitizeSnippet escapes active HTML while preserving <mark>', () => {
  const input = 'Hello <script>alert(1)</script> <mark>World</mark> <img src=x onerror=alert(1)>';
  const out = sanitizeSnippet(input);
  assert.ok(!out.includes('<script>'));
  assert.ok(!out.includes('<img'));
  assert.ok(out.includes('&lt;script&gt;'));
  assert.ok(out.includes('<mark>World</mark>'));
});

test('sanitizeSnippet handles empty and non-string input', () => {
  assert.equal(sanitizeSnippet(''), '');
  assert.equal(sanitizeSnippet(null), '');
  assert.equal(sanitizeSnippet(undefined), '');
});
