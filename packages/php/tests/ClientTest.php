<?php
declare(strict_types=1);
require_once __DIR__ . '/cases.php';

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;

final class ClientTest extends TestCase
{
  public static function cases(): iterable
  {
    foreach (array_keys(unitCases()) as $name) yield $name => [$name];
  }
  #[DataProvider('cases')]
  public function testBehaviour(string $name): void
  {
    unitCases()[$name]();
    $this->addToAssertionCount(1);
  }
}
