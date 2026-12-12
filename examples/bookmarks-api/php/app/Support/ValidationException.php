<?php

namespace App\Support;

use RuntimeException;

final class ValidationException extends RuntimeException
{
    /** @param array<string, list<string>> $errors field => messages, in rule order */
    public function __construct(public readonly array $errors)
    {
        $all = array_merge(...array_values($errors));
        $others = count($all) - 1;
        $suffix = $others === 0 ? '' : sprintf(' (and %d more error%s)', $others, $others === 1 ? '' : 's');
        parent::__construct($all[0] . $suffix);
    }
}
