<?php
declare(strict_types=1);
require __DIR__ . '/cases.php';

use Kelcode\Tooley\{TooleyApiError, TooleyClient, TooleyTransportError, Upload};

$c = new TooleyClient('tfk-fixture', $argv[1], timeout: 5);
if (($argv[2] ?? '') === 'untrusted') {
  raises(TooleyTransportError::class, static fn () => $c->listTools());
  echo "PASS: untrusted TLS certificate rejected\n";
  exit(0);
}
same($c->listTools(), ['tools' => []]);
same($c->getBalance()['available_credits'], 100);
same($c->submitJob('fixture', ['value' => 'test'], idempotencyKey: 'fixture-key')['job_id'], 'j');
$stream = fopen('php://memory', 'w+b');
fwrite($stream, "\x00\xffB"); rewind($stream);
try {
  same($c->submitJob('fixture', files: [new Upload('a.txt', 'A', 'text/plain'), new Upload('b.bin', $stream)], idempotencyKey: 'fixture-key')['job_id'], 'j');
  ok(is_resource($stream));
} finally { fclose($stream); }
same($c->cancelJob('j')['state'], 'cancelled');
$output = $c->downloadOutput('j', 0);
same($output->contentLength(), 5);
same(implode('', iterator_to_array($output->chunks(2))), "\x00\xffABC");
same(raises(TooleyApiError::class, static fn () => $c->getTool('redirect'))->status, 302);
echo "PASS: real cURL JSON, multipart, cancellation, download, redirect and proxy isolation\n";
