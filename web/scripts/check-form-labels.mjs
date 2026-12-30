import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const scriptDir = path.dirname(fileURLToPath(import.meta.url));
const srcRoot = path.resolve(scriptDir, '..', 'src');

function walk(dir, out = []) {
  for (const ent of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, ent.name);
    if (ent.isDirectory()) walk(full, out);
    else if (ent.name.endsWith('.svelte')) out.push(full);
  }
  return out;
}

/**
 * Extract the full opening tag starting at `startIdx`, respecting quoted strings
 * and Svelte `{...}` expressions (which may contain `>` inside arrow functions).
 */
function readTag(content, startIdx) {
  let i = startIdx + 1;
  let braceDepth = 0;
  let quote = null;
  while (i < content.length) {
    const ch = content[i];
    if (quote) {
      if (ch === '\\') {
        i += 2;
        continue;
      }
      if (ch === quote) quote = null;
    } else if (ch === '"' || ch === "'") {
      quote = ch;
    } else if (ch === '{') {
      braceDepth++;
    } else if (ch === '}' && braceDepth > 0) {
      braceDepth--;
    } else if (ch === '>' && braceDepth === 0) {
      return { tag: content.slice(startIdx, i + 1), endIdx: i + 1 };
    }
    i++;
  }
  return { tag: content.slice(startIdx), endIdx: content.length };
}

function getAttr(tag, name) {
  const re = new RegExp(`(?:^|\\s)${name}\\s*=\\s*(?:"([^"]*)"|'([^']*)'|\\{([^}]*)\\})`, 's');
  const m = tag.match(re);
  if (!m) return null;
  return (m[1] ?? m[2] ?? m[3] ?? '').trim();
}

function stripScriptAndStyle(content) {
  return content
    .replace(/<script\b[^>]*>[\s\S]*?<\/script>/gi, (m) => m.replace(/[^\n]/g, ' '))
    .replace(/<style\b[^>]*>[\s\S]*?<\/style>/gi, (m) => m.replace(/[^\n]/g, ' '))
    .replace(/<!--[\s\S]*?-->/g, (m) => m.replace(/[^\n]/g, ' '));
}

function lineNumber(content, idx) {
  let line = 1;
  for (let i = 0; i < idx; i++) {
    if (content.charCodeAt(i) === 10) line++;
  }
  return line;
}

const IGNORE_INPUT_TYPES = new Set(['hidden', 'file', 'checkbox', 'radio']);
const DATE_TIME_TYPES = new Set(['date', 'month', 'time', 'datetime-local']);

const violations = [];
let checkedCount = 0;

for (const file of walk(srcRoot).sort()) {
  const raw = fs.readFileSync(file, 'utf8');
  const markup = stripScriptAndStyle(raw);
  const rel = path.relative(path.resolve(srcRoot, '..'), file);

  // Collect all <label for="..."> targets in this file.
  const labelForTargets = new Set();
  const labelRanges = [];
  const labelOpenStack = [];

  for (let i = 0; i < markup.length; i++) {
    if (markup[i] !== '<') continue;
    if (markup.startsWith('</label>', i)) {
      const start = labelOpenStack.pop();
      if (start !== undefined) labelRanges.push([start, i]);
      continue;
    }
    const openMatch = markup.slice(i, i + 8).match(/^<label(?:\s|>)/i);
    if (openMatch) {
      const { tag, endIdx } = readTag(markup, i);
      const target = getAttr(tag, 'for');
      if (target) labelForTargets.add(target);
      if (!tag.endsWith('/>')) labelOpenStack.push(i);
      i = endIdx - 1;
    }
  }

  const isWrappedInLabel = (idx) => labelRanges.some(([s, e]) => idx > s && idx < e);

  for (let i = 0; i < markup.length; i++) {
    if (markup[i] !== '<') continue;
    const m = markup.slice(i, i + 12).match(/^<(input|select|textarea)(?:\s|>|\/)/i);
    if (!m) continue;
    const kind = m[1].toLowerCase();
    const { tag, endIdx } = readTag(markup, i);
    i = endIdx - 1;

    const inputType = kind === 'input' ? (getAttr(tag, 'type') ?? 'text').toLowerCase() : kind;
    if (kind === 'input' && IGNORE_INPUT_TYPES.has(inputType)) continue;

    checkedCount++;
    const line = lineNumber(markup, i - tag.length + 1);
    const id = getAttr(tag, 'id');
    const hasVisibleLabel = (id !== null && labelForTargets.has(id)) || isWrappedInLabel(i - tag.length + 1);
    const hasAriaLabel = getAttr(tag, 'aria-label') !== null || getAttr(tag, 'aria-labelledby') !== null;

    if (kind === 'input' && DATE_TIME_TYPES.has(inputType)) {
      if (!hasVisibleLabel) {
        violations.push(
          `${rel}:${line} [${inputType}] date/time input must have a visible <label for="..."> (or be wrapped in <label>)`
        );
      }
    } else if (!hasVisibleLabel && !hasAriaLabel) {
      violations.push(
        `${rel}:${line} [${kind}] missing accessible label (add <label for="..."> or aria-label="...")`
      );
    }
  }
}

if (violations.length > 0) {
  console.error(`Form label check failed with ${violations.length} violation(s):`);
  for (const v of violations) {
    console.error(`  - ${v}`);
  }
  process.exit(1);
}

console.log(`check-form-labels: ${checkedCount} form controls verified, 0 violations`);
