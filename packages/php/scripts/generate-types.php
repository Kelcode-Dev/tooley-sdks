<?php
declare(strict_types=1);

// Generate PHPStan/Psalm-style wire array shapes without introducing runtime dependencies.
$package = dirname(__DIR__);
$document = json_decode(file_get_contents(dirname($package, 2) . '/contracts/openapi.json'), true, flags: JSON_THROW_ON_ERROR);
$schemas = $document['components']['schemas'];

function shape(array $schema, array $schemas): string
{
  if (isset($schema['oneOf'])) return implode('|', array_map(static fn ($s) => shape($s, $schemas), $schema['oneOf']));
  foreach (['allOf', 'anyOf', 'not', 'patternProperties', 'prefixItems', 'const'] as $unsupported) {
    if (array_key_exists($unsupported, $schema)) throw new RuntimeException("Unsupported schema keyword: $unsupported");
  }
  if (isset($schema['$ref'])) {
    $prefix = '#/components/schemas/';
    $name = substr($schema['$ref'], strlen($prefix));
    if (!str_starts_with($schema['$ref'], $prefix) || !isset($schemas[$name])) throw new RuntimeException('Unsupported reference');
    return $name;
  }
  if (isset($schema['enum'])) {
    return implode('|', array_map(static fn ($v) => match (true) {
      $v === null => 'null', is_string($v), is_int($v), is_bool($v) => var_export($v, true),
      default => throw new RuntimeException('Unsupported enum value'),
    }, $schema['enum']));
  }
  $type = $schema['type'] ?? null;
  if (is_array($type)) return implode('|', array_map(static fn ($t) => shape(array_replace($schema, ['type' => $t]), $schemas), $type));
  if ($type === 'object') {
    if (!isset($schema['properties'])) {
      if (($schema['additionalProperties'] ?? true) !== true) throw new RuntimeException('Unsupported map schema');
      return 'array<string, mixed>';
    }
    $properties = $schema['properties'];
    $required = $schema['required'] ?? [];
    if (array_diff($required, array_keys($properties))) throw new RuntimeException('Unknown required property');
    $fields = [];
    foreach ($properties as $field => $value) {
      if (!preg_match('/\A[A-Za-z_][A-Za-z0-9_]*\z/', $field)) throw new RuntimeException('Unsupported property name');
      $fields[] = $field . (in_array($field, $required, true) ? '' : '?') . ': ' . shape($value, $schemas);
    }
    return 'array{' . implode(', ', $fields) . '}';
  }
  return match ($type) {
    'array' => 'list<' . shape($schema['items'], $schemas) . '>',
    'string' => 'string', 'integer' => 'int', 'number' => 'float|int', 'boolean' => 'bool', 'null' => 'null',
    default => throw new RuntimeException('Unsupported schema type'),
  };
}

$lines = ['<?php', 'declare(strict_types=1);', 'namespace Kelcode\\Tooley;', '', '/**', ' * Generated from contracts/openapi.json. Do not edit.'];
foreach ($schemas as $name => $schema) {
  if (!preg_match('/\A[A-Za-z_][A-Za-z0-9_]*\z/', $name)) throw new RuntimeException('Invalid schema name');
  $lines[] = ' * @phpstan-type ' . $name . ' ' . shape($schema, $schemas);
}
$lines[] = ' */';
$lines[] = 'final class Schema';
$lines[] = '{';
$lines[] = '  public const API_CONTRACT_VERSION = ' . var_export($document['info']['version'], true) . ';';
$lines[] = '}';
$generated = implode("\n", $lines) . "\n";
$target = $package . '/src/Schema.php';
if (($argv[1] ?? '') === '--check') {
  if (!is_file($target) || file_get_contents($target) !== $generated) {
    fwrite(STDERR, "Generated PHP schema is stale; run composer generate\n"); exit(1);
  }
} elseif (count($argv) === 1) {
  if (file_put_contents($target, $generated) === false) exit(1);
} else { fwrite(STDERR, "Usage: generate-types.php [--check]\n"); exit(1); }
