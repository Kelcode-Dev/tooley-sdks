<?php
declare(strict_types=1);

// Composer autoload is authoritative in CI. This fallback permits offline mock testing.
$autoload = dirname(__DIR__) . '/vendor/autoload.php';
if (is_file($autoload)) require_once $autoload;
else spl_autoload_register(static function (string $class): void {
  $prefix = 'Kelcode\\Tooley\\';
  if (str_starts_with($class, $prefix)) {
    $file = dirname(__DIR__) . '/src/' . substr($class, strlen($prefix)) . '.php';
    if (is_file($file)) require $file;
  }
});
