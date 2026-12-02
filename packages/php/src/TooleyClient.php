<?php
declare(strict_types=1);
namespace Kelcode\Tooley;

/**
 * Synchronous client for trusted server-side use.
 * @phpstan-import-type ToolList from Schema
 * @phpstan-import-type Tool from Schema
 * @phpstan-import-type ToolParams from Schema
 * @phpstan-import-type JobSubmission from Schema
 * @phpstan-import-type Job from Schema
 * @phpstan-import-type OutputIndex from Schema
 * @phpstan-import-type WalletBalance from Schema
 * @phpstan-import-type WalletTransactions from Schema
 * @phpstan-import-type CreditPackList from Schema
 * @phpstan-import-type CheckoutRequest from Schema
 * @phpstan-import-type CheckoutCreated from Schema
 * @phpstan-import-type Purchase from Schema
 * @phpstan-import-type RedeemRequest from Schema
 * @phpstan-import-type RedeemResponse from Schema
 */
final class TooleyClient
{
  public const DEFAULT_API_ORIGIN = 'https://api.tooley.work';
  public const API_CONTRACT_VERSION = Schema::API_CONTRACT_VERSION;
  public readonly string $baseUrl;
  private readonly Transport $transport;

  public function __construct(
    #[\SensitiveParameter] private readonly ?string $apiToken = null,
    string $baseUrl = self::DEFAULT_API_ORIGIN,
    private readonly float $timeout = 60.0,
    ?Transport $transport = null,
  ) {
    if (PHP_INT_SIZE < 8) throw new TooleyError('A 64-bit PHP runtime is required');
    $this->baseUrl = self::origin($baseUrl);
    if ($apiToken !== null && !preg_match('/\A[!-~]+\z/', $apiToken)) throw new \InvalidArgumentException('Invalid API token');
    self::positive($timeout);
    if ($transport === null && !extension_loaded('curl')) throw new TooleyTransportError('The PHP cURL extension is required');
    $this->transport = $transport ?? new CurlTransport();
  }

  private static function positive(float $value): void
  {
    if (!is_finite($value) || $value <= 0 || $value > 2147483) throw new \InvalidArgumentException('Expected positive finite timeout or interval');
  }

  private static function origin(string $value): string
  {
    if (preg_match('~[\x00-\x20\x7f\\\\?#]~', $value) || !str_starts_with($value, 'https://')) {
      throw new \InvalidArgumentException('baseUrl must be an HTTPS origin');
    }
    $url = parse_url($value);
    if ($url === false || empty($url['host']) || isset($url['user']) || isset($url['pass'])
        || !in_array($url['path'] ?? '', ['', '/'], true) || isset($url['query']) || isset($url['fragment'])) {
      throw new \InvalidArgumentException('baseUrl must be an HTTPS origin');
    }
    $host = $url['host'];
    $ipv6 = str_starts_with($host, '[') && str_ends_with($host, ']') && filter_var(substr($host, 1, -1), FILTER_VALIDATE_IP, FILTER_FLAG_IPV6);
    if ((!$ipv6 && !preg_match('/\A[a-zA-Z0-9.-]+\z/', $host)) || (isset($url['port']) && $url['port'] < 1)) {
      throw new \InvalidArgumentException('baseUrl must be an HTTPS origin');
    }
    return 'https://' . strtolower($host) . (isset($url['port']) && $url['port'] !== 443 ? ':' . $url['port'] : '');
  }

  private static function segment(string $value): string
  {
    if ($value === '' || in_array($value, ['.', '..'], true)) throw new \InvalidArgumentException('Invalid path identifier');
    return rawurlencode($value);
  }

  private static function json(#[\SensitiveParameter] array $value): string
  {
    foreach (array_keys($value) as $key) {
      if (!is_string($key)) throw new \InvalidArgumentException('Expected JSON object with string keys');
    }
    try { return json_encode((object) $value, JSON_THROW_ON_ERROR | JSON_UNESCAPED_SLASHES); }
    catch (\JsonException) { throw new \InvalidArgumentException('Could not encode request JSON'); }
  }

  private static function retryAfter(?string $value): ?float
  {
    if ($value === null) return null;
    if (preg_match('/\A[0-9]{1,12}\z/', $value)) return (float) $value;
    $date = \DateTimeImmutable::createFromFormat('!D, d M Y H:i:s \G\M\T', $value, new \DateTimeZone('UTC'));
    if ($date === false || $date->format('D, d M Y H:i:s \G\M\T') !== $value) return null;
    return (float) max(0, $date->getTimestamp() - time());
  }

  private static function decode(Response $response, int $limit = 16777216): array
  {
    $raw = '';
    while (!$response->eof()) {
      $raw .= $response->read(65536);
      if (strlen($raw) > $limit) throw new TooleyProtocolError('Tooley JSON response exceeded size limit');
    }
    try { $value = json_decode($raw, true, flags: JSON_THROW_ON_ERROR); }
    catch (\JsonException) { throw new TooleyProtocolError('Could not read Tooley JSON response'); }
    if (!is_array($value) || !str_starts_with(ltrim($raw), '{')) throw new TooleyProtocolError('Expected a Tooley JSON object');
    return $value;
  }

  private function send(string $method, string $path, bool $auth = false,
    #[\SensitiveParameter] array $headers = [], #[\SensitiveParameter] mixed $body = null,
    int $length = 0, ?float $timeout = null, bool $download = false, #[\SensitiveParameter] array $secrets = []): Response
  {
    $headers = array_merge(['Accept' => $download ? '*/*' : 'application/json', 'Cache-Control' => 'no-store'], $headers);
    if ($auth) {
      if ($this->apiToken === null) throw new TooleyError('An API token is required');
      $headers['Authorization'] = 'Bearer ' . $this->apiToken;
    }
    $response = $this->transport->request($method, $this->baseUrl . $path, $headers, $body, $length, $timeout ?? $this->timeout, $download);
    if ($response->status >= 200 && $response->status < 300) return $response;
    try {
      $code = $response->header('x-error-code');
      if ($code === null) {
        try { $code = self::decode($response, 65536)['code'] ?? null; }
        catch (TooleyProtocolError) { $code = null; }
      }
      if (!is_string($code) || !preg_match('/\A[A-Z][A-Z0-9_]{0,79}\z/', $code)) $code = 'HTTP_ERROR';
      foreach ([$this->apiToken, ...$secrets] as $secret) {
        if (is_string($secret) && $secret !== '' && str_contains($code, $secret)) $code = 'HTTP_ERROR';
      }
      throw new TooleyApiError($response->status, $code, self::retryAfter($response->header('retry-after')));
    } finally { $response->close(); }
  }

  private function request(string $method, string $path, bool $auth = false,
    #[\SensitiveParameter] ?array $payload = null, ?float $timeout = null, #[\SensitiveParameter] array $secrets = []): array
  {
    $body = $payload === null ? null : self::json($payload);
    $response = $this->send($method, $path, $auth, $body === null ? [] : ['Content-Type' => 'application/json'],
      $body, $body === null ? 0 : strlen($body), $timeout, secrets: $secrets);
    try { return self::decode($response); } finally { $response->close(); }
  }

  /** @return ToolList */
  public function listTools(): array { return $this->request('GET', '/v1/tools'); }
  /** @return Tool */
  public function getTool(string $slug): array { return $this->request('GET', '/v1/tools/' . self::segment($slug)); }

  /**
   * @param ToolParams $params Flat JSON object; use stdClass for nested empty objects.
   * @param list<Upload> $files
   * @return JobSubmission
   */
  public function submitJob(string $slug, #[\SensitiveParameter] array $params = [],
    #[\SensitiveParameter] array $files = [], #[\SensitiveParameter] ?string $idempotencyKey = null): array
  {
    $key = $idempotencyKey ?? bin2hex(random_bytes(16));
    if (!preg_match('/\A[!-~]{1,200}\z/', $key)) throw new \InvalidArgumentException('Invalid idempotency key');
    $path = '/v1/tools/' . self::segment($slug) . '/jobs';
    $json = self::json($params);
    $body = $json; $length = strlen($json); $contentType = 'application/json';
    try {
      if ($files !== []) [$body, $length, $contentType] = Multipart::encode($json, $files);
      $response = $this->send('POST', $path, true, ['Content-Type' => $contentType, 'Idempotency-Key' => $key], $body, $length, secrets: [$key]);
      try { $submission = self::decode($response); } finally { $response->close(); }
      if (!is_string($submission['job_id'] ?? null) || $submission['job_id'] === '') throw new TooleyProtocolError('Missing job identifier in submission response');
      return $submission;
    } catch (TooleyError $error) {
      $error->idempotencyKey = $key; throw $error;
    } finally { if (is_resource($body)) fclose($body); }
  }

  /** @return Job */
  public function getJob(string $jobId): array { return $this->request('GET', '/v1/jobs/' . self::segment($jobId), true); }
  /** @return Job */
  public function cancelJob(string $jobId): array { return $this->request('POST', '/v1/jobs/' . self::segment($jobId) . '/cancel', true); }

  /** @return Job Terminal job, including failure or cancellation. */
  public function waitForJob(string $jobId, float $timeout = 300.0, float $interval = 1.0): array
  {
    self::positive($timeout); self::positive($interval);
    $path = '/v1/jobs/' . self::segment($jobId);
    $deadline = hrtime(true) / 1e9 + $timeout;
    try {
      while (true) {
        $remaining = $deadline - hrtime(true) / 1e9;
        if ($remaining <= 0) throw new TooleyTimeoutError('Timed out waiting for Tooley job');
        $delay = $interval;
        try {
          $job = $this->request('GET', $path, true, timeout: min($remaining, $this->timeout));
          $state = $job['state'] ?? null;
          if (($job['id'] ?? null) !== $jobId || !in_array($state, ['validated', 'queued', 'running', 'result', 'failed', 'cancelled'], true)) {
            throw new TooleyProtocolError('Unexpected job identifier or state');
          }
          if (in_array($state, ['result', 'failed', 'cancelled'], true)) return $job;
        } catch (TooleyApiError $error) {
          if ($error->status !== 429) throw $error;
          $delay = max($interval, $error->retryAfter ?? 0.0);
        }
        $remaining = $deadline - hrtime(true) / 1e9;
        if ($remaining <= 0 || $delay >= $remaining) throw new TooleyTimeoutError('Timed out waiting for Tooley job');
        // Bounded sleep, robust on platforms that limit usleep to one second.
        $until = hrtime(true) / 1e9 + $delay;
        do {
          $left = min($until, $deadline) - hrtime(true) / 1e9;
          if ($left > 0) usleep((int) min(999999, ceil($left * 1000000)));
        } while ($left > 0);
      }
    } catch (TooleyError $error) { $error->jobId = $jobId; throw $error; }
  }

  /** @param ToolParams $params @param list<Upload> $files @return Job */
  public function run(string $slug, #[\SensitiveParameter] array $params = [], #[\SensitiveParameter] array $files = [],
    #[\SensitiveParameter] ?string $idempotencyKey = null, float $timeout = 300.0, float $interval = 1.0): array
  {
    self::positive($timeout); self::positive($interval);
    $submission = $this->submitJob($slug, $params, $files, $idempotencyKey);
    return $this->waitForJob($submission['job_id'], $timeout, $interval);
  }

  /** @return OutputIndex */
  public function listOutputs(string $jobId): array { return $this->request('GET', '/v1/jobs/' . self::segment($jobId) . '/outputs', true); }
  public function downloadOutput(string $jobId, int $index): Download
  {
    if ($index < 0) throw new \InvalidArgumentException('Output index must be non-negative');
    $response = $this->send('GET', '/v1/jobs/' . self::segment($jobId) . '/outputs/' . $index, true, download: true);
    return new Download($response);
  }
  /** @return WalletBalance */
  public function getBalance(): array { return $this->request('GET', '/v1/wallet/balance', true); }
  /** @return WalletTransactions */
  public function listTransactions(?int $limit = null): array
  {
    if ($limit !== null && ($limit < 1 || $limit > 200)) throw new \InvalidArgumentException('limit must be between 1 and 200');
    return $this->request('GET', '/v1/wallet/transactions' . ($limit === null ? '' : '?limit=' . $limit), true);
  }
  /** @return CreditPackList */
  public function listCreditPacks(): array { return $this->request('GET', '/v1/credit-packs'); }
  /** @param CheckoutRequest $payload @return CheckoutCreated */
  public function startCheckout(string $packId, #[\SensitiveParameter] array $payload): array
  { return $this->request('POST', '/v1/credit-packs/' . self::segment($packId) . '/checkout', payload: $payload, secrets: array_values($payload)); }
  /** @return Purchase */
  public function getPurchase(string $purchaseId): array { return $this->request('GET', '/v1/purchases/' . self::segment($purchaseId)); }
  /** @param RedeemRequest $payload @return RedeemResponse */
  public function redeemRetrieval(#[\SensitiveParameter] array $payload): array
  { return $this->request('POST', '/v1/retrieval/redeem', payload: $payload, secrets: array_values($payload)); }

  public function __debugInfo(): array { return ['baseUrl' => $this->baseUrl, 'apiToken' => '[redacted]']; }
}
