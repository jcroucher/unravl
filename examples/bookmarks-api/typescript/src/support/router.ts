import type { Request } from './http.ts';

// A small route table: verb + path pattern -> handler, with per-route middleware.
// `{id}` matches ASCII digits only (Laravel's whereNumber()); other `{name}`s match one segment.

export type Handler = (req: Request) => Promise<Reply>;
export type Middleware = (req: Request, next: () => Promise<Reply>) => Promise<Reply>;

export interface Reply {
  status: number;
  body?: unknown; // JSON; undefined means no body
}

interface Route {
  method: string;
  pattern: RegExp;
  names: string[];
  handler: Handler;
  middleware: Middleware[];
  readsInput: boolean;
}

export type Match =
  | { kind: 'found'; route: Route; params: Record<string, string>; allow: string }
  | { kind: 'options'; allow: string }
  | { kind: 'method'; allow: string }
  | { kind: 'none' };

export class Router {
  private routes: Route[] = [];

  add(method: string, path: string, handler: Handler, middleware: Middleware[] = [], readsInput = true): void {
    const names: string[] = [];
    const source = path.replace(/\{(\w+)\}/g, (_, name: string) => {
      names.push(name);
      return name === 'id' ? '([0-9]+)' : '([^/]+)';
    });
    this.routes.push({ method, pattern: new RegExp(`^${source}$`), names, handler, middleware, readsInput });
  }

  get(path: string, handler: Handler, middleware: Middleware[] = [], readsInput = true): void {
    this.add('GET', path, handler, middleware, readsInput);
  }

  post(path: string, handler: Handler, middleware: Middleware[] = []): void {
    this.add('POST', path, handler, middleware);
  }

  delete(path: string, handler: Handler, middleware: Middleware[] = []): void {
    this.add('DELETE', path, handler, middleware);
  }

  // HEAD is routed as GET. `Allow` lists the path's methods (HEAD with GET), sorted, ", "-joined.
  match(method: string, path: string): Match {
    const hits = this.routes
      .map((route) => ({ route, m: route.pattern.exec(path) }))
      .filter((h): h is { route: Route; m: RegExpExecArray } => h.m !== null);
    if (hits.length === 0) return { kind: 'none' };
    const methods = new Set(hits.map((h) => h.route.method));
    if (methods.has('GET')) methods.add('HEAD');
    const allow = [...methods].sort().join(', ');
    if (method === 'OPTIONS') return { kind: 'options', allow };
    const wanted = method === 'HEAD' ? 'GET' : method;
    const hit = hits.find((h) => h.route.method === wanted);
    if (!hit) return { kind: 'method', allow };
    const params = Object.fromEntries(hit.route.names.map((n, i) => [n, hit.m[i + 1]]));
    return { kind: 'found', route: hit.route, params, allow };
  }
}
