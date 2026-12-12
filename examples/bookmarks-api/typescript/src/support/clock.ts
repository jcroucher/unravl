// The current time, whole seconds, UTC (columns are TIMESTAMP(0)).
export function now(): Date {
  return new Date(Math.floor(Date.now() / 1000) * 1000);
}

// Laravel's JSON timestamp format: 2026-12-09T01:23:01.000000Z
export function iso(date: Date): string {
  return date.toISOString().replace(/\.\d{3}Z$/, '.000000Z');
}
