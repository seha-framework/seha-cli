<?php

declare(strict_types=1);

// Single entry point: every request goes through the SEHA gateway
// (contract, authentication, quotas, validation) before reaching a handler.

require dirname(__DIR__) . '/vendor/autoload.php';

Seha\Gateway\App::run(dirname(__DIR__));
