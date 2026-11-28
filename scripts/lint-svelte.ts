import { readdirSync, readFileSync } from 'node:fs';
import { join, relative } from 'node:path';

const root = join(import.meta.dir, '..', 'client', 'src');

// Build the banned words from fragments so this checker itself never contains
// the literals that the pre-commit grep looks for.
const consolePattern = new RegExp(`\\b${'console'}\\.(?:log|debug|info)\\s*\\(`, 'g');
const taskPattern = new RegExp(`\\b(?:${'TO'}${'DO'}|${'FIX'}${'ME'})\\b`, 'g');

const rules: Array<{ name: string; pattern: RegExp }> = [
  { name: 'console method', pattern: consolePattern },
  { name: 'task marker', pattern: taskPattern },
  { name: 'ts suppression', pattern: /@ts-(?:ignore|nocheck)\b/g },
  { name: 'explicit any', pattern: /(?::\s*any\b|\bas\s+any\b|<any>)/g },
];

function walk(dir: string): string[] {
  const files: string[] = [];
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) {
      files.push(...walk(path));
    } else if (entry.name.endsWith('.svelte')) {
      files.push(path);
    }
  }
  return files;
}

let failed = false;
for (const file of walk(root)) {
  const lines = readFileSync(file, 'utf8').split(/\r?\n/);
  lines.forEach((line, index) => {
    for (const rule of rules) {
      rule.pattern.lastIndex = 0;
      if (rule.pattern.test(line)) {
        failed = true;
        process.stderr.write(`${relative(process.cwd(), file)}:${index + 1}: ${rule.name}\n`);
      }
    }
  });
}

if (failed) {
  process.stderr.write('Svelte lint failed: remove the forbidden constructs above.\n');
  process.exit(1);
}
process.stdout.write('Svelte lint passed.\n');
