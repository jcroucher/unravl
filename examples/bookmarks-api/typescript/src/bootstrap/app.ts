import type { IncomingMessage, ServerResponse } from 'node:http';
import type { Config } from '../config/app.ts';
import { connect, type Sql } from '../support/database.ts';
import {
  BODY_LIMIT, HttpError, ValidationError, decodeComponent, json, parseJsonBody, parseQuery, readBody,
  renderError, send, type Request,
} from '../support/http.ts';
import { describe, stderrLogger, type Logger } from '../support/log.ts';
import { Router, type Reply } from '../support/router.ts';
import { apiRoutes } from '../routes/api.ts';
import { webRoutes } from '../routes/web.ts';

export interface App {
  config: Config;
  sql: Sql;
  handle: (req: IncomingMessage, res: ServerResponse) => Promise<void>;
  close: () => Promise<void>;
}

// A request never waits on the database for more than this, pool wait included.
const REQUEST_DB_DEADLINE = 30;

// The one place things are wired: config, database, routes, and the kernel that runs them.
export function createApp(config: Config, log: Logger = stderrLogger): App {
  const sql = connect(config, REQUEST_DB_DEADLINE);
  const router = new Router();
  webRoutes(router);
  apiRoutes(router, sql);

  // Splits the request target into a decoded path (trailing slashes ignored) and a raw query.
  function target(url: string): { path: string; rawQuery: string } {
    const withoutAuthority = url.replace(/^[a-z][a-z0-9+.-]*:\/\/[^/?#]*/i, '');
    const q = withoutAuthority.indexOf('?');
    const rawPath = q === -1 ? withoutAuthority : withoutAuthority.slice(0, q);
    if (!rawPath.startsWith('/')) throw new HttpError(400);
    const path = decodeComponent(rawPath).replace(/(.)\/+$/, '$1');
    return { path, rawQuery: q === -1 ? '' : withoutAuthority.slice(q + 1) };
  }

  async function dispatch(raw: IncomingMessage, res: ServerResponse, path: string, rawQuery: string): Promise<void> {
    // Route match (404, 405, OPTIONS) -> body size (413) -> auth (401) -> input (400) -> validation (422).
    const match = router.match(raw.method ?? 'GET', path);
    if (match.kind === 'none') throw new HttpError(404);
    if (match.kind === 'options') return send(res, 200, null, { Allow: match.allow, 'Content-Length': '0' });
    if (match.kind === 'method') throw new HttpError(405, undefined, { Allow: match.allow });

    const { route } = match;
    const body = route.readsInput ? await readBody(raw, BODY_LIMIT) : Buffer.alloc(0);
    const req: Request = { raw, method: raw.method!, path, params: match.params, rawQuery, body, query: {}, input: {}, user: null };
    const action = async (): Promise<Reply> => {
      if (route.readsInput) {
        req.query = parseQuery(rawQuery);
        req.input = parseJsonBody(raw, body);
      }
      return route.handler(req);
    };
    const run = route.middleware.reduceRight<() => Promise<Reply>>((next, mw) => () => mw(req, next), action);
    const reply = await run();
    if (reply.body === undefined) send(res, reply.status, null);
    else json(res, reply.status, reply.body);
  }

  async function handle(raw: IncomingMessage, res: ServerResponse): Promise<void> {
    res.setHeader('X-Content-Type-Options', 'nosniff');
    res.setHeader('X-Frame-Options', 'SAMEORIGIN');
    let path = (raw.url ?? '/').split('?')[0];
    try {
      const t = target(raw.url ?? '/');
      path = t.path;
      await dispatch(raw, res, t.path, t.rawQuery);
    } catch (error) {
      if (error instanceof ValidationError) {
        const messages = Object.values(error.errors).flat();
        const others = messages.length - 1;
        const message = messages[0] + (others > 0 ? ` (and ${others} more error${others === 1 ? '' : 's'})` : '');
        json(res, 422, { message, errors: error.errors });
      } else if (error instanceof HttpError) {
        renderError(raw, res, path, error.status, error.message, error.headers);
      } else {
        log(describe(error));
        const message = config.debug && error instanceof Error ? describe(error).split('\n')[0] : 'Server Error';
        renderError(raw, res, path, 500, message);
      }
    }
  }

  return {
    config,
    sql,
    handle,
    close: () => sql.end({ timeout: 5 }),
  };
}
