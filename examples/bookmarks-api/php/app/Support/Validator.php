<?php

namespace App\Support;

/**
 * Laravel-style rules, only those the app uses: required, string, array, url, max:n.
 * `field.*` validates each item of a list (items are required).
 */
final class Validator
{
    /**
     * @param array<string, list<string>> $rules in the order errors are reported
     * @return array<string, mixed> only the declared fields that were present
     * @throws ValidationException
     */
    public static function validate(array $input, array $rules): array
    {
        $errors = [];
        $valid = [];
        foreach ($rules as $field => $fieldRules) {
            if (str_ends_with($field, '.*')) {
                $list = substr($field, 0, -2);
                if (!array_key_exists($list, $valid)) {
                    continue;
                }
                foreach ($valid[$list] as $i => $item) {
                    $itemErrors = self::check("$list.$i", $item, ['required', ...$fieldRules]);
                    if ($itemErrors !== []) {
                        $errors["$list.$i"] = $itemErrors;
                    }
                }
                continue;
            }
            $value = $input[$field] ?? null;
            $fieldErrors = self::check($field, $value, $fieldRules);
            if ($fieldErrors !== []) {
                $errors[$field] = $fieldErrors;
            } elseif (self::present($value)) {
                $valid[$field] = $value;
            }
        }
        if ($errors !== []) {
            throw new ValidationException($errors);
        }

        return $valid;
    }

    /** @return list<string> */
    private static function check(string $field, mixed $value, array $rules): array
    {
        if (!self::present($value)) {
            return in_array('required', $rules, true) ? ["The $field field is required."] : [];
        }
        $errors = [];
        foreach ($rules as $rule) {
            [$name, $arg] = explode(':', $rule, 2) + [1 => null];
            switch ($name) {
                case 'string':
                    if (!is_string($value)) {
                        return ["The $field field must be a string."];   // wrong shape: skip the other rules
                    }
                    break;
                case 'array':
                    if (!is_array($value) || !array_is_list($value)) {
                        return ["The $field field must be an array."];
                    }
                    break;
                case 'url':
                    if (!self::isUrl($value)) {
                        $errors[] = "The $field field must be a valid URL.";
                    }
                    break;
                case 'max':
                    if (is_array($value) && count($value) > (int) $arg) {
                        $errors[] = "The $field field must not have more than $arg items.";
                    } elseif (is_string($value) && mb_strlen($value) > (int) $arg) {
                        $errors[] = "The $field field must not be greater than $arg characters.";
                    }
                    break;
            }
        }

        return $errors;
    }

    /** Missing, null, empty string and empty list are "not present". A JSON object `{}` is present. */
    private static function present(mixed $value): bool
    {
        return !($value === null || $value === '' || $value === []);
    }

    /** http or https, optional user:pass@, a host (domain, IPv4 or [IPv6]), optional :port, then path/query/fragment. */
    public static function isUrl(string $value): bool
    {
        $pattern = '~^https?://(?:[^\s\p{Cc}/?#@\[\]]+@)?(?<host>[\p{L}\p{M}0-9-]+(?:\.[\p{L}\p{M}0-9-]+)*|\[(?<ip6>[0-9A-Fa-f:.]+)\])(?::[0-9]+)?(?:[/?#][^\s\p{Cc}]*)?$~iuD';
        if (!preg_match($pattern, $value, $m)) {
            return false;
        }

        return ($m['ip6'] ?? '') === '' || filter_var($m['ip6'], FILTER_VALIDATE_IP, FILTER_FLAG_IPV6) !== false;
    }
}
