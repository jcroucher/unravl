// Logging to stderr. Database drivers put connection URLs (password included) in their errors,
// so everything logged goes through redact() first.

export type Logger = (message: string) => void;

export function redact(text: string): string {
  return text.replace(/([a-z][a-z0-9+.-]*:\/\/)[^\s@]*@/gi, '$1[redacted]@');
}

export function describe(error: unknown): string {
  if (error instanceof Error) return redact(error.stack ?? `${error.name}: ${error.message}`);
  return redact(String(error));
}

export const stderrLogger: Logger = (message) => {
  process.stderr.write(redact(message) + '\n');
};
