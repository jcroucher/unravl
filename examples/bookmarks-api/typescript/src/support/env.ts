import { existsSync, readFileSync } from 'node:fs';

// Loads KEY=value lines from a .env file into `env`. Real environment variables win.
// Supports # comments and optional surrounding single or double quotes.
export function loadDotEnv(path: string, env: NodeJS.ProcessEnv): void {
  if (!existsSync(path)) return;
  for (const line of readFileSync(path, 'utf8').split(/\r?\n/)) {
    const m = /^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.*?)\s*$/.exec(line);
    if (!m || line.trimStart().startsWith('#')) continue;
    let value = m[2];
    const quoted = /^(["'])(.*)\1$/.exec(value);
    if (quoted) value = quoted[2];
    else value = value.replace(/\s+#.*$/, '');
    if (env[m[1]] === undefined) env[m[1]] = value;
  }
}
