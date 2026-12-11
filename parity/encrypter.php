<?php

// Parity helper for the Go port (gblog/internal/laravelcompat).
//   php parity/encrypter.php fixtures         prints Laravel-made payloads and a bcrypt hash as JSON
//   php parity/encrypter.php decrypt <key>    decrypts a payload read from stdin with the given APP_KEY

require __DIR__.'/../vendor/autoload.php';

use Illuminate\Encryption\Encrypter;

$mode = $argv[1] ?? '';

if ($mode === 'fixtures') {
    $key = random_bytes(32);
    $encrypter = new Encrypter($key, 'AES-256-CBC');
    $plaintexts = ['re_test_0123456789abcdef', '', 'ção/ünïcode + "quotes" & <tags>', str_repeat('x', 100)];
    echo json_encode([
        'key' => 'base64:'.base64_encode($key),
        'cases' => array_map(fn (string $plain): array => ['plain' => $plain, 'payload' => $encrypter->encryptString($plain)], $plaintexts),
        'bcrypt' => ['password' => 'correct horse battery staple', 'hash' => password_hash('correct horse battery staple', PASSWORD_BCRYPT, ['cost' => 12])],
    ], JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE).PHP_EOL;
    exit(0);
}

if ($mode === 'decrypt') {
    $key = base64_decode(substr($argv[2] ?? '', 7));
    echo (new Encrypter($key, 'AES-256-CBC'))->decryptString(trim(stream_get_contents(STDIN)));
    exit(0);
}

fwrite(STDERR, "usage: php parity/encrypter.php fixtures|decrypt <key>\n");
exit(2);
