import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, writeFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const dir = mkdtempSync(join(tmpdir(), 'tooley-package-'));
// npm_execpath is provided by npm run and avoids shell execution on Windows.
const npm = (args, cwd = process.cwd()) => execFileSync(process.execPath,
  [process.env.npm_execpath, ...args], { cwd, encoding: 'utf8' });
try {
  const [packed] = JSON.parse(npm(['pack', '--json', '--pack-destination', dir]));
  const files = packed.files.map(file => file.path).sort();
  assert.deepEqual(files, [
    'CHANGELOG.md', 'LICENSE', 'README.md', 'dist/index.cjs', 'dist/index.d.cts',
    'dist/index.d.mts', 'dist/index.mjs', 'dist/schema.cjs', 'dist/schema.d.cts', 'package.json'
  ].sort());
  writeFileSync(join(dir, 'package.json'), '{"private":true}');
  npm(['install', '--offline', '--ignore-scripts', '--no-audit', '--no-fund', '--package-lock=false', join(dir, packed.filename)], dir);
  writeFileSync(join(dir, 'consumer.mjs'), `
    import assert from 'node:assert/strict';
    import { createRequire } from 'node:module';
    import { TooleyClient } from '@kelcode/tooley';
    const require = createRequire(import.meta.url);
    assert.equal(require('@kelcode/tooley').TooleyClient, TooleyClient);
    const client = new TooleyClient({ fetch: async () => Response.json({tools: []}) });
    assert.deepEqual(await client.listTools(), {tools: []});
  `);
  execFileSync(process.execPath, [join(dir, 'consumer.mjs')], {cwd: dir, stdio: 'inherit'});
  for (const ext of ['mts', 'cts']) {
    writeFileSync(join(dir, `consumer.${ext}`), `
      import { TooleyClient, type Job, type WalletBalance } from '@kelcode/tooley';
      const client = new TooleyClient();
      const job: Promise<Job> = client.getJob('test');
      const balance: Promise<WalletBalance> = client.getBalance();
      // @ts-expect-error job identifiers are strings
      client.getJob(123);
      void job; void balance;
    `);
  }
  // Use the installed compiler's public npm CLI, not an internal package subpath.
  // An explicit project isolates consumer checks from the SDK's own tsconfig.
  const config = join(dir, 'tsconfig.json');
  writeFileSync(config, JSON.stringify({
    compilerOptions: {
      noEmit: true, strict: true, module: 'NodeNext', target: 'ES2022',
      lib: ['ES2022', 'DOM', 'DOM.Iterable']
    },
    files: ['consumer.mts', 'consumer.cts']
  }));
  execFileSync(process.execPath,
    [process.env.npm_execpath, 'run', 'test:consumer', '--', '--project', config],
    {cwd: process.cwd(), stdio: 'inherit'});
  console.log('Packed SDK: file allowlist, ESM, CommonJS and TypeScript consumers passed');
} finally {
  rmSync(dir, {recursive: true, force: true});
}
