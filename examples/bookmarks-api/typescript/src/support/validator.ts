import { isIPv4, isIPv6 } from 'node:net';
import { ValidationError, type Input } from './http.ts';

// Only the rules this app uses, with Laravel's messages and order:
// required, then the type (string, array), then the format (url, email), then the size (max).

export type Rule = 'required' | 'string' | 'array' | 'url' | 'email' | { max: number } | { each: Rule[] };

const length = (s: string) => [...s].length;
const present = (v: unknown) => v !== undefined && v !== null && v !== '' && !(Array.isArray(v) && v.length === 0);

const DOMAIN = /^[\p{L}\p{M}0-9-]+(\.[\p{L}\p{M}0-9-]+)*$/u;
const URL_SHAPE = /^https?:\/\/(?:[^\s\p{Cc}@/?#]*@)?(\[[^\]]*\]|[^\s\p{Cc}:/?#[\]]+)(?::[0-9]+)?(?:[/?#][^\s\p{Cc}]*)?$/iu;

// Laravel's url:http,https (validation.md): domain, IPv4 or bracketed IPv6 host; any port.
export function isUrl(value: string): boolean {
  const m = URL_SHAPE.exec(value);
  if (!m) return false;
  const host = m[1];
  if (host.startsWith('[')) return isIPv6(host.slice(1, -1));
  return isIPv4(host) || DOMAIN.test(host);
}

export function isEmail(value: string): boolean {
  return /^[^\s@\p{Cc}]+@[^\s@\p{Cc}]+$/u.test(value) && DOMAIN.test(value.slice(value.lastIndexOf('@') + 1));
}

function check(field: string, value: unknown, rules: Rule[], errors: [string, string][]): void {
  if (!present(value)) {
    if (rules.includes('required')) errors.push([field, `The ${field} field is required.`]);
    return;
  }
  const own: string[] = [];
  const each = rules.find((r): r is { each: Rule[] } => typeof r === 'object' && 'each' in r);
  for (const rule of rules) {
    if (rule === 'string' && typeof value !== 'string') {
      errors.push([field, `The ${field} field must be a string.`]);
      return; // wrong type: the other rules are skipped
    }
    if (rule === 'array' && !Array.isArray(value)) {
      errors.push([field, `The ${field} field must be an array.`]);
      return;
    }
    if (rule === 'url' && !isUrl(value as string)) own.push(`The ${field} field must be a valid URL.`);
    if (rule === 'email' && !isEmail(value as string)) own.push(`The ${field} field must be a valid email address.`);
    if (typeof rule === 'object' && 'max' in rule) {
      if (Array.isArray(value) && value.length > rule.max) own.push(`The ${field} field must not have more than ${rule.max} items.`);
      if (typeof value === 'string' && length(value) > rule.max) own.push(`The ${field} field must not be greater than ${rule.max} characters.`);
    }
  }
  for (const message of own) errors.push([field, message]);
  if (each && Array.isArray(value)) value.forEach((item, i) => check(`${field}.${i}`, item, each.each, errors));
}

// Returns only the declared fields, or throws a ValidationError (422) with every message.
export function validate(input: Input, rules: Record<string, Rule[]>): Record<string, unknown> {
  const errors: [string, string][] = [];
  const data: Record<string, unknown> = {};
  for (const [field, fieldRules] of Object.entries(rules)) {
    check(field, input[field], fieldRules, errors);
    data[field] = present(input[field]) ? input[field] : null;
  }
  if (errors.length > 0) {
    const grouped: Record<string, string[]> = {};
    for (const [field, message] of errors) (grouped[field] ??= []).push(message);
    throw new ValidationError(grouped);
  }
  return data;
}
