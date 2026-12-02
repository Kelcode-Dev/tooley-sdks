<?php
declare(strict_types=1);
namespace Kelcode\Tooley;

final class Upload
{
  /** @param string|resource $data Bytes or an open readable, blocking binary stream (caller owns it). */
  public function __construct(
    public readonly string $filename,
    #[\SensitiveParameter] public readonly mixed $data,
    public readonly string $contentType = 'application/octet-stream',
  ) {
    if ($filename === '' || preg_match('~[\x00-\x1f\x7f"/\\\\]~', $filename)
        || in_array($filename, ['.', '..'], true)) {
      throw new \InvalidArgumentException('Invalid upload filename');
    }
    if (!preg_match('~\A[a-zA-Z0-9!#$&^_.+-]+/[a-zA-Z0-9!#$&^_.+-]+\z~', $contentType)) {
      throw new \InvalidArgumentException('Invalid upload content type');
    }
    if (!is_string($data) && (!is_resource($data) || get_resource_type($data) !== 'stream')) {
      throw new \InvalidArgumentException('Upload data must be bytes or a readable stream');
    }
  }

  public function __debugInfo(): array { return ['filename' => '[redacted]', 'data' => '[redacted]']; }
}
