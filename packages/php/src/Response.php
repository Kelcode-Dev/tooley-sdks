<?php
declare(strict_types=1);
namespace Kelcode\Tooley;

/** Owns a seekable response stream; close or consume through Download. */
final class Response
{
  /** @param array<string,string> $headers Lower-case names. @param resource $body */
  public function __construct(public readonly int $status, public readonly array $headers,
    #[\SensitiveParameter] private mixed $body)
  {
    if (!is_resource($body) || get_resource_type($body) !== 'stream') {
      throw new \InvalidArgumentException('Expected response stream');
    }
  }

  public function header(string $name): ?string { return $this->headers[strtolower($name)] ?? null; }

  public function read(int $size): string
  {
    if ($size <= 0 || !is_resource($this->body)) throw new \LogicException('Invalid response read');
    $chunk = @fread($this->body, $size);
    if ($chunk === false) throw new TooleyTransportError('Could not read Tooley response');
    return $chunk;
  }

  public function eof(): bool { return !is_resource($this->body) || feof($this->body); }

  public function close(): void
  {
    if (is_resource($this->body)) fclose($this->body);
    $this->body = null;
  }

  public function __destruct() { $this->close(); }
  public function __debugInfo(): array { return ['status' => $this->status, 'body' => '[redacted]']; }
}
