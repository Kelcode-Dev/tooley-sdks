<?php
declare(strict_types=1);

function run(array $command, string $cwd): void
{
  $process = proc_open($command, [0 => STDIN, 1 => STDOUT, 2 => STDERR], $pipes, $cwd);
  if (!is_resource($process) || proc_close($process) !== 0) throw new RuntimeException('Package check command failed');
}
function clean(string $directory): void
{
  if (!is_dir($directory)) return;
  $iterator = new RecursiveIteratorIterator(new RecursiveDirectoryIterator($directory, FilesystemIterator::SKIP_DOTS), RecursiveIteratorIterator::CHILD_FIRST);
  foreach ($iterator as $entry) {
    if ($entry->isLink() || !$entry->isDir()) unlink($entry->getPathname());
    else rmdir($entry->getPathname());
  }
  rmdir($directory);
}
$package = dirname(__DIR__);
$work = sys_get_temp_dir() . '/tooley-composer-' . bin2hex(random_bytes(12));
if (!mkdir($work, 0700)) throw new RuntimeException('Could not create package test directory');
try {
  run(['composer', 'archive', '--format=zip', '--dir=' . $work, '--file=tooley', '--no-plugins', '--no-scripts', '--no-interaction'], $package);
  $archive = new ZipArchive();
  if ($archive->open($work . '/tooley.zip') !== true) throw new RuntimeException('Could not open archive');
  $expected = ['CHANGELOG.md', 'LICENSE', 'README.md', 'composer.json'];
  foreach (glob($package . '/src/*.php') as $file) $expected[] = 'src/' . basename($file);
  sort($expected);
  $actual = [];
  for ($i = 0; $i < $archive->numFiles; $i++) {
    $name = $archive->getNameIndex($i);
    if (!str_ends_with($name, '/')) $actual[] = $name;
  }
  sort($actual);
  if ($actual !== $expected) throw new RuntimeException('Unexpected distribution contents: ' . implode(', ', $actual));
  foreach ($actual as $file) {
    if ($archive->getFromName($file) !== file_get_contents($package . '/' . $file)) throw new RuntimeException('Distribution content mismatch');
  }
  if (!$archive->extractTo($work . '/package')) throw new RuntimeException('Could not extract distribution');
  $archive->close();
  $consumer = $work . '/consumer'; mkdir($consumer, 0700);
  $manifest = [
    'name' => 'test/tooley-consumer',
    'require' => ['kelcode/tooley' => '0.1.0'],
    'repositories' => [
      ['type' => 'path', 'url' => '../package', 'options' => ['symlink' => false, 'versions' => ['kelcode/tooley' => '0.1.0']]],
      ['packagist.org' => false],
    ],
    'config' => ['allow-plugins' => false],
  ];
  file_put_contents($consumer . '/composer.json', json_encode($manifest, JSON_THROW_ON_ERROR));
  putenv('COMPOSER_DISABLE_NETWORK=1');
  run(['composer', 'install', '--no-dev', '--no-plugins', '--no-scripts', '--no-interaction', '--no-progress'], $consumer);
  // Reuse the mock suite from a clean consumer, not the source tree's autoloader.
  mkdir($consumer . '/tests');
  foreach (['bootstrap.php', 'cases.php', 'run.php'] as $file) copy($package . '/tests/' . $file, $consumer . '/tests/' . $file);
  $smoke = <<<'PHP'
<?php
require __DIR__ . '/vendor/autoload.php';
$reflection = new ReflectionClass(Kelcode\Tooley\TooleyClient::class);
if (!str_starts_with($reflection->getFileName(), __DIR__ . '/vendor/kelcode/tooley/')) throw new RuntimeException('Not an installed SDK');
if (Kelcode\Tooley\TooleyClient::API_CONTRACT_VERSION !== '1.3.0') throw new RuntimeException('Incorrect contract version');
PHP;
  // Use the version of the checked-in contract rather than a hardcoded release number.
  $contract = json_decode(file_get_contents(dirname($package, 2) . '/contracts/openapi.json'), true, flags: JSON_THROW_ON_ERROR)['info']['version'];
  $smoke = str_replace("'1.3.0'", var_export($contract, true), $smoke);
  file_put_contents($consumer . '/smoke.php', $smoke);
  run([PHP_BINARY, 'smoke.php'], $consumer);
  run([PHP_BINARY, 'tests/run.php'], $consumer);
  echo "Composer archive allowlist, consumer installation and installed-package tests passed\n";
} finally { clean($work); }
