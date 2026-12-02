<?php
declare(strict_types=1);
require __DIR__ . '/cases.php';
foreach (unitCases() as $name => $check) {
  $check(); echo "PASS: $name\n";
}
echo count(unitCases()) . " mock transport checks passed\n";
