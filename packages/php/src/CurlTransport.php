<?php
declare(strict_types=1);
namespace Kelcode\Tooley;

final class CurlTransport implements Transport
{
  private const JSON_LIMIT = 16777216;
  private const ERROR_LIMIT = 65536;

  public function request(string $method, string $url, #[\SensitiveParameter] array $headers,
    #[\SensitiveParameter] mixed $body, int $bodyLength, float $timeout, bool $download): Response
  {
    $stream = $download ? @tmpfile() : @fopen('php://temp', 'w+b');
    if ($stream === false) throw new TooleyTransportError('Could not allocate response stream');
    $curl = curl_init($url);
    if ($curl === false) { fclose($stream); throw new TooleyTransportError('Could not initialise Tooley request'); }
    $responseHeaders = [];
    $status = 0;
    $received = 0;
    $tooLarge = false;
    $limitError = false;
    try {
      $wireHeaders = [];
      foreach ($headers as $key => $value) $wireHeaders[] = "$key: $value";
      $wireHeaders[] = 'Expect:';
      $ms = (int) max(1, min(2147483647, ceil($timeout * 1000)));
      $options = [
        CURLOPT_CUSTOMREQUEST => $method,
        CURLOPT_HTTPHEADER => $wireHeaders,
        CURLOPT_FOLLOWLOCATION => false,
        CURLOPT_MAXREDIRS => 0,
        CURLOPT_SSL_VERIFYPEER => true,
        CURLOPT_SSL_VERIFYHOST => 2,
        CURLOPT_PROXY => '',
        CURLOPT_NETRC => CURL_NETRC_IGNORED,
        CURLOPT_TIMEOUT_MS => $ms,
        CURLOPT_CONNECTTIMEOUT_MS => $ms,
        CURLOPT_NOSIGNAL => true,
        CURLOPT_HEADERFUNCTION => static function ($handle, string $line) use (&$responseHeaders, &$status): int {
          if (preg_match('~\AHTTP/\S+\s+(\d{3})~', $line, $match)) {
            $status = (int) $match[1]; $responseHeaders = [];
          } elseif (($colon = strpos($line, ':')) !== false) {
            $key = strtolower(substr($line, 0, $colon));
            if (in_array($key, ['content-type', 'content-length', 'content-disposition', 'retry-after', 'x-error-code'], true)) {
              $responseHeaders[$key] = trim(substr($line, $colon + 1));
            }
          }
          return strlen($line);
        },
        CURLOPT_WRITEFUNCTION => static function ($handle, string $chunk) use ($stream, $download, &$status, &$received, &$tooLarge, &$limitError): int {
          $size = strlen($chunk);
          $limit = $status >= 300 ? self::ERROR_LIMIT : ($download ? PHP_INT_MAX : self::JSON_LIMIT);
          if ($size > $limit - $received) {
            if ($status >= 300) {
              // Discard excess error bytes without retaining untrusted data.
              $limitError = true; return $size;
            }
            $tooLarge = true; return 0;
          }
          if ($limitError) return $size;
          $written = @fwrite($stream, $chunk);
          if ($written === false) return 0;
          $received += $written;
          return $written;
        },
      ];
      if (defined('CURLOPT_PROTOCOLS_STR')) $options[CURLOPT_PROTOCOLS_STR] = 'HTTPS';
      else $options[CURLOPT_PROTOCOLS] = CURLPROTO_HTTPS;
      if (is_resource($body)) {
        // CURLOPT_UPLOAD plus a custom POST method streams a known-length multipart body.
        $options[CURLOPT_UPLOAD] = true;
        $options[CURLOPT_INFILE] = $body;
        $options[CURLOPT_INFILESIZE] = $bodyLength;
      } elseif (is_string($body) || $method === 'POST') {
        $options[CURLOPT_POSTFIELDS] = $body ?? '';
      }
      if (!curl_setopt_array($curl, $options)) throw new TooleyTransportError('Could not configure Tooley request');
      if (curl_exec($curl) === false) {
        if ($tooLarge) throw new TooleyProtocolError('Tooley JSON response exceeded size limit');
        if (curl_errno($curl) === CURLE_OPERATION_TIMEDOUT) throw new TooleyTimeoutError('Tooley API request timed out');
        throw new TooleyTransportError('Could not complete Tooley API request');
      }
      $status = (int) curl_getinfo($curl, CURLINFO_RESPONSE_CODE);
      if ($status < 100 || !rewind($stream)) throw new TooleyProtocolError('Invalid Tooley response');
      $response = new Response($status, $responseHeaders, $stream);
      $stream = null;
      return $response;
    } finally {
      // CurlHandle is released when it goes out of scope; curl_close is deprecated in PHP 8.5.
      unset($curl);
      if (is_resource($stream)) fclose($stream);
    }
  }
}
