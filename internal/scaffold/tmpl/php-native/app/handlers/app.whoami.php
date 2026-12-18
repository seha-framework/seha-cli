<?php

declare(strict_types=1);

use Seha\Unit\Request;

// Route app.whoami (GET /v1/me): the authenticated caller.
return [
    'op' => 'app.whoami',
    'input' => null,
    'handle' => fn(Request $r): array => [
        'sub' => $r->requireSubject(),
        'scopes' => $r->scopes,
        'unit' => 'php',
    ],
];
