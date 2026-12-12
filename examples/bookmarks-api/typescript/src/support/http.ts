import type { IncomingMessage, ServerResponse } from 'node:http';

// Request and response helpers: abort(), JSON/HTML error rendering, body and input reading.

export const BODY_LIMIT = 2 * 1024 * 1024;

const REASONS: Record<number, string> = {
  400: 'Bad Request',
  401: 'Unauthenticated.',
  404: 'Not Found',
  405: 'Method Not Allowed',
  413: 'The POST data is too large.',
  500: 'Server Error',
};

export class HttpError extends Error {
  status: number;
  headers: Record<string, string>;
  constructor(status: number, message?: string, headers: Record<string, string> = {}) {
    super(message ?? REASONS[status] ?? 'Error');
    this.status = status;
    this.headers = headers;
  }
}

export class ValidationError extends Error {
  errors: Record<string, string[]>;
  constructor(errors: Record<string, string[]>) {
    super('The given data was invalid.');
    this.errors = errors;
  }
}

export function abort(status: number, message?: string, headers?: Record<string, string>): never {
  throw new HttpError(status, message, headers);
}

export type Input = Record<string, unknown>;

export interface Request {
  raw: IncomingMessage;
  method: string;
  path: string;
  params: Record<string, string>;
  rawQuery: string;
  body: Buffer;
  query: Input;
  input: Input;
  user: { id: string; email: string } | null;
}

export function send(res: ServerResponse, status: number, body: string | null, headers: Record<string, string> = {}): void {
  if (res.headersSent) return;
  for (const [k, v] of Object.entries(headers)) res.setHeader(k, v);
  if (body === null) {
    res.writeHead(status);
    res.end();
    return;
  }
  res.setHeader('Content-Length', Buffer.byteLength(body));
  res.writeHead(status);
  res.end(body);
}

export function json(res: ServerResponse, status: number, value: unknown, headers: Record<string, string> = {}): void {
  send(res, status, JSON.stringify(value), { 'Content-Type': 'application/json', ...headers });
}

// Laravel's expectsJson(): the most preferred Accept type (highest q, first on a tie; missing q
// is 1, unreadable q is 0) contains /json or +json; or an XHR that accepts anything.
export function wantsJson(req: IncomingMessage, path: string): boolean {
  if (path.startsWith('/api/')) return true;
  const accept = (req.headers.accept ?? '').trim();
  let best: string | null = null;
  let bestQ = -1;
  for (const part of accept.split(',')) {
    const [type, ...params] = part.split(';').map((s) => s.trim());
    if (!type) continue;
    let q = 1;
    for (const p of params) {
      const m = /^q\s*=\s*(.*)$/i.exec(p);
      if (m) q = /^\d+(\.\d+)?$/.test(m[1]) ? Number(m[1]) : 0;
    }
    if (q > bestQ) {
      best = type.toLowerCase();
      bestQ = q;
    }
  }
  if (best !== null && (best.includes('/json') || best.includes('+json'))) return true;
  const anything = best === null || best === '*/*' || best === '*';
  return req.headers['x-requested-with'] === 'XMLHttpRequest' && anything;
}

function escapeHtml(s: string): string {
  return s.replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#039;' })[c]!);
}

export function renderError(req: IncomingMessage, res: ServerResponse, path: string, status: number, message: string, headers: Record<string, string> = {}): void {
  if (wantsJson(req, path)) {
    json(res, status, { message }, headers);
    return;
  }
  const page = `<!DOCTYPE html>\n<html lang="en"><head><meta charset="utf-8"><title>${status} ${escapeHtml(message)}</title></head>` +
    `<body><h1>${status}</h1><p>${escapeHtml(message)}</p></body></html>\n`;
  send(res, status, page, { 'Content-Type': 'text/html; charset=utf-8', ...headers });
}

// Reads the body, refusing more than `limit` bytes with a 413 (without destroying the socket,
// so the response can still be sent; the connection is then closed).
export function readBody(req: IncomingMessage, limit = BODY_LIMIT): Promise<Buffer> {
  const tooLarge = () => new HttpError(413, undefined, { Connection: 'close' });
  const declared = req.headers['content-length'];
  if (declared !== undefined && Number(declared) > limit) return Promise.reject(tooLarge());
  return new Promise((resolve, reject) => {
    const chunks: Buffer[] = [];
    let size = 0;
    const onData = (chunk: Buffer) => {
      size += chunk.length;
      if (size > limit) {
        req.off('data', onData);
        req.pause();
        reject(tooLarge());
        return;
      }
      chunks.push(chunk);
    };
    req.on('data', onData);
    req.on('end', () => resolve(Buffer.concat(chunks)));
    req.on('error', reject);
  });
}

const utf8 = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true });

// Percent-decodes a path or query component strictly: a bad %XX, bytes that aren't UTF-8, or a
// NUL is malformed input (400). `plus` decodes '+' as a space (query strings).
export function decodeComponent(raw: string, plus = false): string {
  const bytes: number[] = [];
  // Node gives the request line as latin1 text: each char is one byte.
  for (let i = 0; i < raw.length; i++) {
    const c = raw.charCodeAt(i);
    if (c === 0x25) {
      const hex = raw.slice(i + 1, i + 3);
      if (!/^[0-9A-Fa-f]{2}$/.test(hex)) abort(400);
      bytes.push(parseInt(hex, 16));
      i += 2;
    } else if (plus && c === 0x2b) {
      bytes.push(0x20);
    } else {
      bytes.push(c & 0xff);
    }
  }
  let text: string;
  try {
    text = utf8.decode(new Uint8Array(bytes));
  } catch {
    abort(400);
  }
  if (text.includes('\0')) abort(400);
  return text;
}

// Trim strings and turn empty strings into null, recursively (TrimStrings +
// ConvertEmptyStringsToNull). This app has no password fields.
export function normalise(value: unknown): unknown {
  if (typeof value === 'string') {
    const t = value.trim();
    return t === '' ? null : t;
  }
  if (Array.isArray(value)) return value.map(normalise);
  if (value !== null && typeof value === 'object') {
    return Object.fromEntries(Object.entries(value).map(([k, v]) => [k, normalise(v)]));
  }
  return value;
}

// Only '&' separates parameters; the last of a repeated one wins; `name[]=x` makes a list.
export function parseQuery(raw: string): Input {
  const out: Input = {};
  for (const pair of raw.split('&')) {
    if (pair === '') continue;
    const eq = pair.indexOf('=');
    const key = decodeComponent(eq === -1 ? pair : pair.slice(0, eq), true);
    const value = decodeComponent(eq === -1 ? '' : pair.slice(eq + 1), true);
    if (key.endsWith('[]') && key.length > 2) {
      const name = key.slice(0, -2);
      const list = Array.isArray(out[name]) ? (out[name] as unknown[]) : [];
      list.push(value);
      out[name] = list;
    } else {
      out[key] = value;
    }
  }
  return normalise(out) as Input;
}

const INVALID_JSON = 'The request body is not valid JSON.';

// JSON bodies (Content-Type containing "json"). Anything else, an empty body, or JSON that isn't
// an object is empty input. Invalid JSON (including invalid UTF-8 and lone surrogates) is a 400.
export function parseJsonBody(req: IncomingMessage, body: Buffer): Input {
  if (!(req.headers['content-type'] ?? '').toLowerCase().includes('json')) return {};
  let text: string;
  try {
    text = utf8.decode(body);
  } catch {
    abort(400, INVALID_JSON);
  }
  if (text.trim() === '') return {};
  let value: unknown;
  try {
    value = JSON.parse(text);
  } catch {
    abort(400, INVALID_JSON);
  }
  // Walk every key and string (iteratively) for lone surrogates and NULs. Nesting deeper than
  // 512 levels (PHP's json_decode limit) is refused, so later recursive steps can't overflow.
  let nul = false;
  const stack: [unknown, number][] = [[value, 0]];
  while (stack.length > 0) {
    const [v, depth] = stack.pop()!;
    if (typeof v === 'string') {
      if (!v.isWellFormed()) abort(400, INVALID_JSON);
      if (v.includes('\0')) nul = true;
    } else if (v !== null && typeof v === 'object') {
      if (depth >= 512) abort(400, INVALID_JSON);
      for (const [k, item] of Object.entries(v)) {
        if (!Array.isArray(v)) stack.push([k, depth + 1]);
        stack.push([item, depth + 1]);
      }
    }
  }
  if (nul) abort(400);
  if (value === null || typeof value !== 'object' || Array.isArray(value)) return {};
  return normalise(value) as Input;
}
