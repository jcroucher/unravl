<?php

namespace App\Support;

final class Env
{
    /** Real environment variables, over the values in a .env file (local development only). */
    public static function load(string $file): array
    {
        $values = [];
        if (is_file($file)) {
            foreach (file($file, FILE_IGNORE_NEW_LINES) as $line) {
                $line = trim($line);
                if ($line === '' || $line[0] === '#' || !str_contains($line, '=')) {
                    continue;
                }
                [$key, $value] = array_map('trim', explode('=', $line, 2));
                if (strlen($value) >= 2 && ($value[0] === '"' || $value[0] === "'") && $value[-1] === $value[0]) {
                    $value = substr($value, 1, -1);
                }
                $values[$key] = $value;
            }
        }

        return array_merge($values, getenv());
    }
}
