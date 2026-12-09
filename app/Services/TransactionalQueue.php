<?php

namespace App\Services;

use Illuminate\Database\Connection;
use LogicException;

/**
 * Article alerts and mail tests are queued inside the transaction that records them. That is
 * only atomic when the database queue writes its jobs through the same connection.
 */
final class TransactionalQueue
{
    public static function ensureSharesConnection(Connection $connection): void
    {
        $queueConnection = config('queue.connections.database.connection') ?? config('database.default');
        if ($queueConnection !== $connection->getName()) {
            throw new LogicException('The database queue must use the application database connection (unset DB_QUEUE_CONNECTION).');
        }
    }
}
