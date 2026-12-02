<?php
declare(strict_types=1);
namespace Kelcode\Tooley;

final class TooleyApiError extends TooleyError
{
  public function __construct(
    public readonly int $status,
    public readonly string $errorCode,
    public readonly ?float $retryAfter = null,
  ) {
    parent::__construct("Tooley API returned HTTP $status");
  }
}
