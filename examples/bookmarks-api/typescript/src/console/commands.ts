import type { Config } from '../config/app.ts';
import { connect, type Sql } from '../support/database.ts';
import { fresh, migrate, rollback } from '../support/migrator.ts';
import { isEmail } from '../support/validator.ts';
import { createUser, findUserByEmail, normaliseEmail } from '../models/User.ts';
import { createToken } from '../models/PersonalAccessToken.ts';

// The artisan console: `node src/main.ts <command> [args]`. Each command returns an exit code.

export const PROGRAM = 'node src/main.ts';

export interface Io {
  out: (line: string) => void;
  err: (line: string) => void;
}

interface Command {
  usage: string;
  description: string;
  args: [number, number]; // min, max positional arguments
  production?: boolean; // refuses in production without --force
  run: (sql: Sql, args: string[], io: Io) => Promise<number>;
}

const COMMANDS: Record<string, Command> = {
  migrate: {
    usage: 'migrate [--force]', description: 'Run the database migrations', args: [0, 0], production: true,
    run: async (sql, _args, io) => (await migrate(sql, io.out), 0),
  },
  'migrate:fresh': {
    usage: 'migrate:fresh [--force]', description: 'Drop all tables and re-run all migrations', args: [0, 0], production: true,
    run: async (sql, _args, io) => (await fresh(sql, io.out), 0),
  },
  'migrate:rollback': {
    usage: 'migrate:rollback [--force]', description: 'Roll back the last database migration batch', args: [0, 0], production: true,
    run: async (sql, _args, io) => (await rollback(sql, io.out), 0),
  },
  'user:create': {
    usage: 'user:create <email> <name>', description: 'Create a user', args: [2, 2],
    run: async (sql, [email, name], io) => {
      const errors: string[] = [];
      if (!isEmail(email.trim())) errors.push('The email field must be a valid email address.');
      if (name.trim() === '') errors.push('The name field is required.');
      else if ([...name.trim()].length > 255) errors.push('The name field must not be greater than 255 characters.');
      if (errors.length === 0 && (await findUserByEmail(sql, email))) errors.push('The email has already been taken.');
      if (errors.length > 0) {
        errors.forEach(io.err);
        return 1;
      }
      const user = await createUser(sql, email, name.trim());
      io.out(`User created: ${user.email} (id ${user.id})`);
      return 0;
    },
  },
  'token:create': {
    usage: 'token:create <email> [name]', description: 'Create an API token for a user', args: [1, 2],
    run: async (sql, [email, name], io) => {
      const user = await findUserByEmail(sql, email);
      if (!user) {
        io.err(`No user with the email ${normaliseEmail(email)}.`);
        return 1;
      }
      const token = await createToken(sql, user.id, name?.trim() || 'cli');
      io.out(`Token created for ${user.email}.`);
      io.out(`Token: ${token}`);
      io.out('Copy it now: it will not be shown again.');
      return 0;
    },
  },
};

function list(io: Io): number {
  io.out(`Usage: ${PROGRAM} <command> [arguments]`);
  io.out('');
  io.out('Available commands:');
  io.out(`  ${'serve'.padEnd(20)} Serve the application (the default with no command)`);
  io.out(`  ${'list'.padEnd(20)} List commands`);
  for (const [name, c] of Object.entries(COMMANDS)) io.out(`  ${name.padEnd(20)} ${c.description}`);
  return 0;
}

// Runs one command. `sql` may be given (tests); otherwise one is connected and closed here.
export async function runCommand(argv: string[], config: Config, io: Io, sql?: Sql): Promise<number> {
  const force = argv.includes('--force'); // flags may come anywhere
  const [name, ...args] = argv.filter((a) => a !== '--force');
  if (name === 'list') return list(io);
  const command = COMMANDS[name];
  if (!command) {
    io.err(`Command "${name}" is not defined.`);
    return 1;
  }
  if (args.length < command.args[0] || args.length > command.args[1]) {
    io.err(`Usage: ${PROGRAM} ${command.usage}`);
    return 1;
  }
  if (command.production && config.env === 'production' && !force) {
    io.err('Application in production. Use --force to run.');
    return 1;
  }
  const db = sql ?? connect(config, 0);
  try {
    return await command.run(db, args, io);
  } finally {
    if (!sql) await db.end({ timeout: 5 });
  }
}
