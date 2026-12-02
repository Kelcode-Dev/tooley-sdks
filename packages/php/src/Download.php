<?php
declare(strict_types=1);
namespace Kelcode\Tooley;

/** Disk-backed response; bytes are fetched before this object is returned. */
final class Download
{
  public function __construct(private readonly Response $response) {}
  public function contentType(): ?string { return $this->response->header('content-type'); }
  public function contentDisposition(): ?string { return $this->response->header('content-disposition'); }
  public function contentLength(): ?int
  {
    $value = $this->response->header('content-length');
    return $value !== null && preg_match('/\A[0-9]{1,18}\z/', $value) ? (int) $value : null;
  }
  /** @return \Generator<int,string> Single-pass byte chunks. */
  public function chunks(int $chunkSize = 65536): \Generator
  {
    if ($chunkSize < 1 || $chunkSize > 1048576) throw new \InvalidArgumentException('Invalid chunk size');
    try {
      while (!$this->response->eof()) {
        $chunk = $this->response->read($chunkSize);
        if ($chunk !== '') yield $chunk;
      }
    } finally { $this->close(); }
  }
  public function close(): void { $this->response->close(); }
  public function __destruct() { $this->close(); }
}
