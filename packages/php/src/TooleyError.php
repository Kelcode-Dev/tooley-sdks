<?php
declare(strict_types=1);
namespace Kelcode\Tooley;

class TooleyError extends \RuntimeException
{
  public ?string $jobId = null;
  public ?string $idempotencyKey = null;
}
