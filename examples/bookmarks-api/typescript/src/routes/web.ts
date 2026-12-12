import type { Router } from '../support/router.ts';

export function webRoutes(router: Router): void {
  // Health check: no auth, no database, never reads its input.
  router.get('/up', async () => ({ status: 200, body: { status: 'up' } }), [], false);
}
