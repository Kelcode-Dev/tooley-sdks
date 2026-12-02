<?php
declare(strict_types=1);
namespace Kelcode\Tooley;

/** @internal Builds the repeated files parts without buffering file contents in RAM. */
final class Multipart
{
  /** @param list<Upload> $files @return array{resource,int,string} */
  public static function encode(#[\SensitiveParameter] string $json, #[\SensitiveParameter] array $files): array
  {
    $boundary = 'tooley-' . bin2hex(random_bytes(24));
    $stream = @tmpfile();
    if ($stream === false) throw new TooleyTransportError('Could not allocate upload stream');
    try {
      self::write($stream, "--$boundary\r\nContent-Disposition: form-data; name=\"params\"\r\n\r\n$json\r\n");
      foreach ($files as $file) {
        if (!$file instanceof Upload) throw new \InvalidArgumentException('Expected Upload instances');
        self::write($stream, "--$boundary\r\nContent-Disposition: form-data; name=\"files\"; filename=\"{$file->filename}\"\r\nContent-Type: {$file->contentType}\r\n\r\n");
        if (is_resource($file->data)) {
          if (@stream_copy_to_stream($file->data, $stream) === false) throw new TooleyTransportError('Could not read upload');
        } else self::write($stream, $file->data);
        self::write($stream, "\r\n");
      }
      self::write($stream, "--$boundary--\r\n");
      $size = ftell($stream);
      if ($size === false || !rewind($stream)) throw new TooleyTransportError('Could not prepare upload');
      return [$stream, $size, "multipart/form-data; boundary=$boundary"];
    } catch (\Throwable $error) {
      fclose($stream); throw $error;
    }
  }

  /** @param resource $stream */
  private static function write($stream, #[\SensitiveParameter] string $bytes): void
  {
    if (@fwrite($stream, $bytes) !== strlen($bytes)) throw new TooleyTransportError('Could not prepare upload');
  }
}
