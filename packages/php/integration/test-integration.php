<?php
declare(strict_types=1);
// Maintainer-only live checks. Explicit failures; no raw response or exception logging.
require dirname(__DIR__) . '/vendor/autoload.php';

use Kelcode\Tooley\{TooleyApiError, TooleyClient, Upload};

const SLUG = 'colour-converter';
const COLOUR = ['value' => '#336699', 'from_format' => 'hex'];

function requireCheck(bool $condition): void { if (!$condition) throw new RuntimeException('Integration check failed'); }
function quietWallet(TooleyClient $c): array
{
  $b = $c->getBalance(); requireCheck($b['reserved_credits'] === 0); return $b;
}
function sameBalance(TooleyClient $c, array $before): void
{
  $after = $c->getBalance();
  requireCheck($after['available_credits'] === $before['available_credits'] && $after['reserved_credits'] === $before['reserved_credits']);
}
function ledger(TooleyClient $c, string $jobId, int $price, string $closure): void
{
  $rows = array_values(array_filter($c->listTransactions(200)['transactions'], static fn ($row) => ($row['job_id'] ?? null) === $jobId));
  requireCheck(count($rows) === 2);
  $movements = [];
  foreach ($rows as $row) $movements[$row['kind']] = [$row['delta_available'], $row['delta_reserved']];
  requireCheck(count($movements) === 2 && ($movements['reserve'] ?? null) === [-$price, $price]);
  requireCheck(($movements[$closure] ?? null) === ($closure === 'settle' ? [0, -$price] : [$price, -$price]));
}
function expectError(callable $operation, int $status, ?string $code = null): array
{
  try { $result = $operation(); if ($result instanceof \Kelcode\Tooley\Download) $result->close(); }
  catch (TooleyApiError $error) {
    requireCheck($error->status === $status && ($code === null || $error->errorCode === $code));
    return [$error->status, $error->errorCode];
  }
  throw new RuntimeException('Expected API refusal');
}
function submit(TooleyClient $c, string $slug = SLUG, array $params = COLOUR, array $files = []): array
{
  $key = bin2hex(random_bytes(16));
  if (getenv('TOOLEY_PRIVATE_TEST_LOGS') === '1') echo "Submission key: $key\n";
  $s = $c->submitJob($slug, $params, $files, $key);
  requireCheck($s['deduplicated'] === false);
  if (getenv('TOOLEY_PRIVATE_TEST_LOGS') === '1') echo 'Job ID: ' . $s['job_id'] . "\n";
  return [$s, $key];
}
function finish(TooleyClient $c, array $s, string $state): array
{
  $j = $c->waitForJob($s['job_id']);
  requireCheck($j['state'] === $state && $j['id'] === $s['job_id']);
  ledger($c, $j['id'], $s['price_credits'], $state === 'result' ? 'settle' : 'release');
  return $j;
}
function smoke(TooleyClient $c): void
{
  requireCheck(count($c->listTools()['tools']) > 0 && $c->getTool(SLUG)['id'] === SLUG);
  $c->listCreditPacks(); $c->getBalance(); $c->listTransactions(1);
  echo "PASS: catalogue, authentication and wallet\n";
}
function positive(TooleyClient $c): void
{
  $before = quietWallet($c);
  $colourPrice = $c->getTool(SLUG)['credits']; $zipPrice = $c->getTool('zip-create')['credits'];
  requireCheck($before['available_credits'] >= $colourPrice + $zipPrice);
  [$s, $key] = submit($c);
  $replay = $c->submitJob(SLUG, COLOUR, idempotencyKey: $key);
  requireCheck($replay['job_id'] === $s['job_id'] && $replay['deduplicated'] === true);
  $job = finish($c, $s, 'result');
  requireCheck($job['result']['metadata']['hex'] === '#336699');
  echo "PASS: flat JSON, idempotency and exact settlement\n";
  $key = bin2hex(random_bytes(16));
  if (getenv('TOOLEY_PRIVATE_TEST_LOGS') === '1') echo "ZIP submission key: $key\n";
  $job = $c->run('zip-create', files: [new Upload('hello.txt', "Hello from the Tooley PHP SDK!\n", 'text/plain')], idempotencyKey: $key);
  requireCheck($job['state'] === 'result');
  ledger($c, $job['id'], $zipPrice, 'settle');
  $outputs = $c->listOutputs($job['id'])['outputs']; requireCheck(count($outputs) === 1);
  $out = $c->downloadOutput($job['id'], $outputs[0]['index']);
  try {
    $prefix = ''; $length = 0;
    foreach ($out->chunks() as $chunk) { if (strlen($prefix) < 4) $prefix .= substr($chunk, 0, 4 - strlen($prefix)); $length += strlen($chunk); }
    requireCheck($prefix === "PK\x03\x04" && ($out->contentLength() === null || $out->contentLength() === $length));
  } finally { $out->close(); }
  requireCheck($before['available_credits'] - quietWallet($c)['available_credits'] === $colourPrice + $zipPrice);
  echo "PASS: multipart upload, run, ZIP download and settlement\n";
}
function negative(TooleyClient $c): void
{
  $before = quietWallet($c); $price = $c->getTool(SLUG)['credits']; requireCheck($before['available_credits'] >= $price * 2);
  $invalid = new TooleyClient('tfk-invalid-test-token', $c->baseUrl);
  expectError($invalid->getBalance(...), 401, 'J_CREDENTIAL_INVALID');
  expectError(static fn () => $c->getTool('nonexistent-sdk-test-tool'), 404, 'J_TOOL_NOT_COMMERCIAL');
  foreach ([[[], 'V_MISSING_PARAM'], [[...COLOUR, 'unexpected' => true], 'V_UNKNOWN_PARAM'], [['value' => 12345], 'V_INVALID_PARAM']] as [$params, $code]) {
    expectError(static fn () => $c->submitJob(SLUG, $params), 422, $code);
  }
  sameBalance($c, $before);
  [$s, $key] = submit($c);
  expectError(static fn () => $c->submitJob(SLUG, [...COLOUR, 'value' => '#FF0000'], idempotencyKey: $key), 409, 'J_IDEMPOTENCY_CONFLICT');
  finish($c, $s, 'result');
  $middle = quietWallet($c); requireCheck($before['available_credits'] - $middle['available_credits'] === $price);
  $bad = ['value' => 'not-a-colour', 'from_format' => 'hex'];
  [$s, $key] = submit($c, params: $bad); $j = finish($c, $s, 'failed');
  requireCheck($j['error']['code'] === 'E_BAD_COLOUR' && $j['error']['retryable'] === false);
  $replay = $c->submitJob(SLUG, $bad, idempotencyKey: $key);
  requireCheck($replay['state'] === 'failed' && $replay['deduplicated'] === true && $replay['job_id'] === $s['job_id']);
  sameBalance($c, $middle);
  echo "PASS: credentials, validation, idempotency conflict and failed-job release\n";
}
function edge(TooleyClient $c, TooleyClient $secondary, TooleyClient $empty): void
{
  $ownerBefore = quietWallet($c); $secondaryBefore = quietWallet($secondary); $emptyBefore = quietWallet($empty);
  $price = $c->getTool(SLUG)['credits']; requireCheck($ownerBefore['available_credits'] >= $price);
  $emptyLedger = $empty->listTransactions(200); $secondaryLedger = $secondary->listTransactions(200);
  expectError(static fn () => $empty->submitJob(SLUG, COLOUR), 402, 'J_WALLET_INSUFFICIENT');
  sameBalance($empty, $emptyBefore); requireCheck($empty->listTransactions(200) === $emptyLedger);
  [$s] = submit($c); $j = finish($c, $s, 'result');
  $index = $c->listOutputs($j['id'])['outputs'][0]['index'];
  $output = $c->downloadOutput($j['id'], $index);
  try { $length = 0; foreach ($output->chunks() as $chunk) $length += strlen($chunk); requireCheck($length > 0); }
  finally { $output->close(); }
  $missing = bin2hex(random_bytes(16));
  foreach ([$secondary->getJob(...), $secondary->listOutputs(...), static fn ($id) => $secondary->downloadOutput($id, $index), $secondary->cancelJob(...)] as $operation) {
    requireCheck(expectError(static fn () => $operation($j['id']), 404) === expectError(static fn () => $operation($missing), 404));
  }
  sameBalance($secondary, $secondaryBefore); requireCheck($secondary->listTransactions(200) === $secondaryLedger);
  requireCheck($ownerBefore['available_credits'] - quietWallet($c)['available_credits'] === $price);
  echo "PASS: insufficient credits, wallet isolation and exact accounting\n";
}
function cancel(TooleyClient $c): void
{
  $before = quietWallet($c); requireCheck($before['available_credits'] >= $c->getTool(SLUG)['credits']);
  [$s, $key] = submit($c);
  try { $j = $c->cancelJob($s['job_id']); }
  catch (TooleyApiError $error) {
    requireCheck($error->status === 409 && $error->errorCode === 'J_NOT_CANCELABLE');
    $j = $c->waitForJob($s['job_id']); requireCheck(in_array($j['state'], ['result', 'failed'], true) && $j['id'] === $s['job_id']);
    $settled = $j['state'] === 'result'; ledger($c, $j['id'], $s['price_credits'], $settled ? 'settle' : 'release');
    requireCheck($before['available_credits'] - quietWallet($c)['available_credits'] === ($settled ? $s['price_credits'] : 0));
    echo "PASS: HTTP 409 cancellation conflict and ledger closure (queued cancellation not exercised)\n";
    return;
  }
  requireCheck($j['state'] === 'cancelled' && $j['id'] === $s['job_id']); finish($c, $s, 'cancelled');
  $replay = $c->submitJob(SLUG, COLOUR, idempotencyKey: $key);
  requireCheck($replay['state'] === 'cancelled' && $replay['deduplicated'] === true && $replay['job_id'] === $s['job_id']);
  sameBalance($c, $before); echo "PASS: queued cancellation and reservation release\n";
}

try {
  $mode = $argv[1] ?? ''; requireCheck(in_array($mode, ['all','smoke','positive','negative','edge','cancel'], true));
  $origin = getenv('TOOLEY_API_URL'); requireCheck(is_string($origin) && $origin !== '');
  // Only explicitly named origins; production opt-in must be present before any request.
  $public = new TooleyClient(baseUrl: $origin);
  requireCheck($public->baseUrl !== TooleyClient::DEFAULT_API_ORIGIN || getenv('TOOLEY_ALLOW_PRODUCTION') === '1');
  $clients = [];
  foreach (['TOOLEY_API_TOKEN','TOOLEY_SECONDARY_API_TOKEN','TOOLEY_EMPTY_API_TOKEN'] as $name) {
    $token = getenv($name); requireCheck(is_string($token) && $token !== ''); $clients[] = new TooleyClient($token, $origin);
  }
  [$c, $secondary, $empty] = $clients;
  $a = quietWallet($c); $b = quietWallet($secondary); $e = quietWallet($empty);
  requireCheck(count(array_unique([$a['wallet_id'], $b['wallet_id'], $e['wallet_id']])) === 3);
  requireCheck($a['available_credits'] > 0 && $b['available_credits'] > 0 && $e['available_credits'] === 0);
  $operations = ['smoke' => static fn () => smoke($c), 'positive' => static fn () => positive($c), 'negative' => static fn () => negative($c), 'edge' => static fn () => edge($c, $secondary, $empty), 'cancel' => static fn () => cancel($c)];
  foreach ($mode === 'all' ? $operations : [$mode => $operations[$mode]] as $operation) $operation();
} catch (TooleyApiError $error) {
  fwrite(STDERR, 'FAIL: API HTTP ' . $error->status . "\n"); exit(1);
} catch (Throwable $error) {
  // Never log exception arguments, response data, job identifiers or secrets.
  $line = $error->getFile() === __FILE__ ? $error->getLine() : null;
  foreach ($error->getTrace() as $frame) if (($frame['file'] ?? '') === __FILE__) { $line ??= $frame['line']; break; }
  fwrite(STDERR, 'FAIL: integration check at line ' . ($line ?? 'unknown') . "\n"); exit(1);
}
