<?php

declare(strict_types=1);

// Entry point of the PHP unit. Started by ./lode run, never exposed to the network:
// the gateway authenticates every call before it reaches this process.

require __DIR__ . '/vendor/autoload.php';

use Seha\Unit\Server;

$unit = new Server(Server::tokenFromEnv());
$unit->loadHandlers(__DIR__ . '/handlers', __DIR__ . '/../../contract');
$unit->serveModels(dirname(__DIR__, 2));
$unit->serve((string) getenv('SEHA_UNIT_SOCKET'));
