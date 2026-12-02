<?php
declare(strict_types=1);
require_once __DIR__ . '/bootstrap.php';

use Kelcode\Tooley\{Download, Response, TooleyApiError, TooleyClient, TooleyError, TooleyProtocolError, TooleyTimeoutError, TooleyTransportError, Transport, Upload};

final class MockTransport implements Transport
{
  public array $calls = [];
  public function __construct(private array $responses) {}
  public function request(string $method, string $url, array $headers, mixed $body, int $bodyLength, float $timeout, bool $download): Response
  {
    $wire = is_resource($body) ? stream_get_contents($body) : $body;
    same($wire === null ? 0 : strlen($wire), $bodyLength);
    $this->calls[] = compact('method', 'url', 'headers', 'wire', 'timeout', 'download');
    if (!$this->responses) throw new RuntimeException('Unexpected request');
    $next = array_shift($this->responses);
    if ($next instanceof Throwable) throw $next;
    [$status, $data, $headers] = $next;
    $stream = fopen('php://memory', 'w+b');
    fwrite($stream, is_array($data) ? json_encode((object) $data, JSON_THROW_ON_ERROR) : $data);
    rewind($stream);
    return new Response($status, $headers, $stream);
  }
}
function same(mixed $actual, mixed $expected): void
{
  if ($actual !== $expected) throw new RuntimeException('Unexpected value: ' . var_export($actual, true));
}
function ok(bool $condition): void { if (!$condition) throw new RuntimeException('Check failed'); }
function raises(string $class, callable $operation): Throwable
{
  try { $operation(); } catch (Throwable $error) {
    if (!$error instanceof $class) throw $error;
    return $error;
  }
  throw new RuntimeException('Expected exception not raised: ' . $class);
}
function response(mixed $data = [], int $status = 200, array $headers = []): array { return [$status, $data, $headers]; }
function client(MockTransport $transport, ?string $token = 'tfk-synthetic'): TooleyClient
{ return new TooleyClient($token, transport: $transport); }

function unitCases(): array
{
  return [
    'all routes and authentication' => static function (): void {
      $t = new MockTransport(array_fill(0, 11, response())); $c = client($t);
      $c->listTools(); $c->getTool('colour'); $c->getJob('a/b'); $c->cancelJob('j'); $c->listOutputs('j');
      $c->getBalance(); $c->listTransactions(10); $c->listCreditPacks();
      $c->startCheckout('p', ['email' => 'a@example.test', 'email_confirmation' => 'a@example.test', 'ack' => 'given']);
      $c->getPurchase('p'); $c->redeemRetrieval(['retrieval_id' => 'r', 'secret' => 'synthetic']);
      same(array_column($t->calls, 'url'), array_map(static fn ($path) => TooleyClient::DEFAULT_API_ORIGIN . $path, [
        '/v1/tools', '/v1/tools/colour', '/v1/jobs/a%2Fb', '/v1/jobs/j/cancel', '/v1/jobs/j/outputs', '/v1/wallet/balance',
        '/v1/wallet/transactions?limit=10', '/v1/credit-packs', '/v1/credit-packs/p/checkout', '/v1/purchases/p', '/v1/retrieval/redeem']));
      same(array_column($t->calls, 'method'), ['GET','GET','GET','POST','GET','GET','GET','GET','POST','GET','POST']);
      same(array_map(static fn ($call) => isset($call['headers']['Authorization']), $t->calls), [false,false,true,true,true,true,true,false,false,false,false]);
    },
    'origin and header injection rejected before request' => static function (): void {
      $t = new MockTransport([]);
      foreach (['http://example.test', 'https://example.test/path', 'https://user@example.test', 'https://example.test?x', 'https://example.test#x', "https://example.test\r\n", 'https://example.test\\evil', 'https://exa%mple.test', 'https://example.test:0'] as $origin) {
        raises(InvalidArgumentException::class, static fn () => new TooleyClient(baseUrl: $origin, transport: $t));
      }
      raises(InvalidArgumentException::class, static fn () => new TooleyClient("secret\r\nX: y", transport: $t));
      same((new TooleyClient(baseUrl: 'https://EXAMPLE.test:443/', transport: $t))->baseUrl, 'https://example.test');
      same((new TooleyClient(baseUrl: 'https://[::1]:8443', transport: $t))->baseUrl, 'https://[::1]:8443');
      same(count($t->calls), 0);
    },
    'local input validation' => static function (): void {
      $t = new MockTransport([]); $c = client($t);
      raises(InvalidArgumentException::class, static fn () => $c->getJob('..'));
      raises(InvalidArgumentException::class, static fn () => $c->listTransactions(201));
      raises(InvalidArgumentException::class, static fn () => $c->downloadOutput('j', -1));
      raises(InvalidArgumentException::class, static fn () => $c->submitJob('x', idempotencyKey: 'a b'));
      raises(InvalidArgumentException::class, static fn () => $c->submitJob('x', ['bad' => NAN]));
      raises(InvalidArgumentException::class, static fn () => $c->submitJob('x', [1]));
      raises(InvalidArgumentException::class, static fn () => $c->run('x', timeout: 0));
      raises(InvalidArgumentException::class, static fn () => new Upload("a\r\n.txt", 'x'));
      raises(InvalidArgumentException::class, static fn () => new Upload('a.txt', 'x', "text/plain\r\nX: y"));
      raises(TooleyError::class, static fn () => client($t, null)->getBalance());
      same(count($t->calls), 0);
    },
    'flat JSON and explicit object encoding' => static function (): void {
      $t = new MockTransport([response(['job_id' => 'j'], 202), response(['job_id' => 'j'], 202)]); $c = client($t);
      $c->submitJob('x', ['value' => '#336699', 'options' => (object) []], idempotencyKey: 'key');
      $c->submitJob('x');
      same($t->calls[0]['wire'], '{"value":"#336699","options":{}}');
      same($t->calls[1]['wire'], '{}'); same($t->calls[0]['headers']['Idempotency-Key'], 'key');
      ok((bool) preg_match('/\A[0-9a-f]{32}\z/', $t->calls[1]['headers']['Idempotency-Key']));
    },
    'repeated file parts, binary bytes and caller-owned stream' => static function (): void {
      $t = new MockTransport([response(['job_id' => 'j'], 202)]); $c = client($t);
      $stream = fopen('php://memory', 'w+b'); fwrite($stream, "\x00\xffB"); rewind($stream);
      try {
        $c->submitJob('zip-create', files: [new Upload('a.txt', 'A', 'text/plain'), new Upload('b.bin', $stream)]);
        $call = $t->calls[0]; $boundary = substr($call['headers']['Content-Type'], strlen('multipart/form-data; boundary='));
        same($call['wire'], "--$boundary\r\nContent-Disposition: form-data; name=\"params\"\r\n\r\n{}\r\n--$boundary\r\nContent-Disposition: form-data; name=\"files\"; filename=\"a.txt\"\r\nContent-Type: text/plain\r\n\r\nA\r\n--$boundary\r\nContent-Disposition: form-data; name=\"files\"; filename=\"b.bin\"\r\nContent-Type: application/octet-stream\r\n\r\n\x00\xffB\r\n--$boundary--\r\n");
        ok(is_resource($stream));
      } finally { fclose($stream); }
    },
    'submission errors keep idempotency key without retries' => static function (): void {
      $t = new MockTransport([new TooleyTransportError('Synthetic transport error')]); $c = client($t);
      $e = raises(TooleyTransportError::class, static fn () => $c->submitJob('x', idempotencyKey: 'key'));
      same($e->idempotencyKey, 'key'); same(count($t->calls), 1);
      $t = new MockTransport([response([], 202)]); $c = client($t);
      same(raises(TooleyProtocolError::class, static fn () => $c->submitJob('x', idempotencyKey: 'k'))->idempotencyKey, 'k');
    },
    'replay and idempotency conflict' => static function (): void {
      $t = new MockTransport([response(['job_id' => 'j', 'deduplicated' => true]), response(['code' => 'J_IDEMPOTENCY_CONFLICT'], 409)]); $c = client($t);
      same($c->submitJob('x', idempotencyKey: 'k')['deduplicated'], true);
      $e = raises(TooleyApiError::class, static fn () => $c->submitJob('x', idempotencyKey: 'k'));
      same([$e->status, $e->errorCode, $e->idempotencyKey], [409, 'J_IDEMPOTENCY_CONFLICT', 'k']); same(count($t->calls), 2);
    },
    'bounded polling and terminal failures returned' => static function (): void {
      $t = new MockTransport([response(['job_id' => 'j'], 202), response(['id' => 'j', 'state' => 'running']), response(['id' => 'j', 'state' => 'failed'])]);
      same(client($t)->run('x', timeout: 1, interval: .001)['state'], 'failed');
      same(array_column($t->calls, 'method'), ['POST', 'GET', 'GET']); ok($t->calls[1]['timeout'] <= 1);
      foreach (['cancelled', 'result'] as $state) {
        $t = new MockTransport([response(['id' => 'j', 'state' => $state])]); same(client($t)->waitForJob('j')['state'], $state);
      }
    },
    'rate limit polling only, retry-after respected' => static function (): void {
      $t = new MockTransport([response(['code' => 'R_RATE_LIMIT'], 429, ['retry-after' => '0']), response(['id' => 'j', 'state' => 'result'])]);
      same(client($t)->waitForJob('j', 1, .001)['state'], 'result'); same(count($t->calls), 2);
      $t = new MockTransport([response(['code' => 'R_RATE_LIMIT'], 429, ['retry-after' => '30'])]);
      same(raises(TooleyTimeoutError::class, static fn () => client($t)->waitForJob('j', .1))->jobId, 'j'); same(count($t->calls), 1);
      $t = new MockTransport([response(['code' => 'R_RATE_LIMIT'], 429, ['retry-after' => gmdate('D, d M Y H:i:s', time()+60) . ' GMT'])]);
      $e = raises(TooleyApiError::class, static fn () => client($t)->submitJob('x'));
      ok($e->retryAfter >= 55); same(count($t->calls), 1);
    },
    'unexpected poll identifiers, states and transport failures' => static function (): void {
      foreach ([response(['id' => 'other', 'state' => 'result']), response(['id' => 'j', 'state' => 'deleted']), response('invalid JSON')] as $reply) {
        $t = new MockTransport([$reply]); same(raises(TooleyProtocolError::class, static fn () => client($t)->waitForJob('j'))->jobId, 'j');
      }
      $t = new MockTransport([new TooleyTimeoutError('Synthetic timeout')]); same(raises(TooleyTimeoutError::class, static fn () => client($t)->waitForJob('j'))->jobId, 'j');
      same(count($t->calls), 1);
    },
    'safe API errors and no redemption retry' => static function (): void {
      $t = new MockTransport([response(['code' => 'S_FAILURE', 'message' => 'secret-value'], 503)]);
      $e = raises(TooleyApiError::class, static fn () => client($t)->redeemRetrieval(['retrieval_id' => 'r', 'secret' => 'secret-value']));
      same($e->getMessage(), 'Tooley API returned HTTP 503'); same($e->errorCode, 'S_FAILURE'); same(count($t->calls), 1);
      $t = new MockTransport([response(['code' => 'SECRET'], 502)]);
      same(raises(TooleyApiError::class, static fn () => client($t, 'SECRET')->getBalance())->errorCode, 'HTTP_ERROR');
      $t = new MockTransport([response('proxy HTML', 502)]);
      same(raises(TooleyApiError::class, static fn () => client($t)->getBalance())->errorCode, 'HTTP_ERROR');
    },
    'downloads and expiry' => static function (): void {
      $t = new MockTransport([response('abcdef', 200, ['content-type' => 'application/octet-stream', 'content-length' => '6', 'content-disposition' => 'attachment; filename="x"']), response(['code' => 'R_EXPIRED'], 410)]); $c = client($t);
      $out = $c->downloadOutput('j', 0); same($out->contentLength(), 6); same($out->contentType(), 'application/octet-stream');
      same(iterator_to_array($out->chunks(2)), ['ab','cd','ef']); $out->close();
      same($t->calls[0]['download'], true); same($t->calls[0]['url'], TooleyClient::DEFAULT_API_ORIGIN . '/v1/jobs/j/outputs/0');
      same(raises(TooleyApiError::class, static fn () => $c->downloadOutput('j', 0))->status, 410);
    },
    'malformed JSON and redirect responses rejected' => static function (): void {
      foreach (['[]','null','invalid'] as $raw) {
        $t = new MockTransport([response($raw)]); raises(TooleyProtocolError::class, static fn () => client($t)->listTools());
      }
      $t = new MockTransport([response('', 302)]); same(raises(TooleyApiError::class, static fn () => client($t)->getBalance())->status, 302);
      same(count($t->calls), 1);
    },
  ];
}
