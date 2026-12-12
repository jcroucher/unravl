// Entry point. No arguments (or `serve`) serves; anything else is a console command:
//   node src/main.ts migrate --force
//   node src/main.ts user:create ann@example.com Ann
import { ConfigError, loadConfig } from './config/app.ts';
import { createApp } from './bootstrap/app.ts';
import { runCommand } from './console/commands.ts';
import { loadDotEnv } from './support/env.ts';
import { describe, stderrLogger } from './support/log.ts';
import { serve } from './support/server.ts';

loadDotEnv(new URL('../.env', import.meta.url).pathname, process.env);
const [command = 'serve', ...args] = process.argv.slice(2);

try {
  const config = loadConfig(process.env);
  if (command === 'serve') {
    serve(createApp(config), stderrLogger);
  } else {
    const io = { out: (l: string) => process.stdout.write(l + '\n'), err: (l: string) => process.stderr.write(l + '\n') };
    process.exitCode = await runCommand([command, ...args], config, io);
  }
} catch (error) {
  stderrLogger(error instanceof ConfigError ? error.message : describe(error));
  process.exitCode = 1;
}
