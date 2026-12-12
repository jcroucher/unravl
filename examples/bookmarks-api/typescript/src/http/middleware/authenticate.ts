import type { Sql } from '../../support/database.ts';
import { abort } from '../../support/http.ts';
import type { Middleware } from '../../support/router.ts';
import { userIdForToken } from '../../models/PersonalAccessToken.ts';
import { findUser } from '../../models/User.ts';

// `Authorization: Bearer <id>|<secret>`: the scheme in any case, one or more spaces, the token.
export function bearerToken(header: string | undefined): string | null {
  const m = /^(\S+) +(.*)$/.exec(header ?? '');
  if (!m || m[1].toLowerCase() !== 'bearer') return null;
  const token = m[2].trim();
  return token === '' || /[\s,]/.test(token) ? null : token;
}

export function authenticate(sql: Sql): Middleware {
  return async (req, next) => {
    const token = bearerToken(req.raw.headers.authorization);
    const userId = token === null ? null : await userIdForToken(sql, token);
    const user = userId === null ? null : await findUser(sql, userId);
    if (!user) abort(401);
    req.user = { id: user.id, email: user.email };
    return next();
  };
}
