<?php
declare(strict_types=1);
namespace Kelcode\Tooley;

/** Trusted transport override for testing. Never follow redirects or retry requests. */
interface Transport
{
  /**
   * @param array<string,string> $headers
   * @param string|resource|null $body Caller-owned body, at its beginning.
   */
  public function request(string $method, string $url, #[\SensitiveParameter] array $headers,
    #[\SensitiveParameter] mixed $body, int $bodyLength, float $timeout, bool $download): Response;
}
