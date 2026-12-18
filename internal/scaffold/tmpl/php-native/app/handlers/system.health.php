<?php

declare(strict_types=1);

// Route system.health (GET /v1/health).
return [
    'op' => 'system.health',
    'input' => null,
    'handle' => fn(): array => ['status' => 'up'],
];
