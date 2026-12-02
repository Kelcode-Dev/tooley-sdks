import assert from 'node:assert/strict';
import { randomUUID } from 'node:crypto';
import { writeFile } from 'node:fs/promises';
import { TooleyClient, TooleyApiError } from '@kelcode/tooley';

// Opt-in live integration tests. Never invoked by the normal unit-test command.
const mode = process.argv[2];
const modes = ['smoke', 'positive', 'negative', 'edge', 'cancel', 'expiry'];
const slug = 'colour-converter';
const colour = { value: '#336699', from_format: 'hex' };
let checks = 0;
const publicLogs = process.env.TOOLEY_PUBLIC_TEST_LOGS === '1';

function privateLog(...args) {
  if (!publicLogs) console.log(...args);
}

class ConfigurationError extends Error {}
function requireConfig(condition, message) {
  if (!condition) throw new ConfigurationError(message);
}

function pass(message) {
  checks++;
  console.log(`PASS: ${message}`);
}

function makeClient(apiToken) {
  return new TooleyClient({ baseUrl: process.env.TOOLEY_API_URL, apiToken });
}

function sameBalance(before, after) {
  assert.equal(after.available_credits, before.available_credits, 'available credits');
  assert.equal(after.reserved_credits, before.reserved_credits, 'reserved credits');
}

async function expectError(fn, status, code) {
  try {
    const result = await fn();
    // Do not consume or print a foreign output if the API unexpectedly exposes it.
    if (result?.body instanceof ReadableStream) await result.body.cancel();
  } catch (error) {
    assert.ok(error instanceof TooleyApiError, 'expected an API error');
    assert.equal(error.status, status, 'HTTP status');
    if (code) assert.equal(error.code, code, 'API error code');
    return { status: error.status, code: error.code, message: error.message };
  }
  assert.fail(`Expected HTTP ${status}, but the operation succeeded`);
}

async function ledger(client, id, price, outcome) {
  const { transactions } = await client.listTransactions(200);
  const rows = transactions.filter(tx => tx.job_id === id);
  assert.equal(rows.length, 2, 'exactly two ledger entries for job');
  const movements = Object.fromEntries(rows.map(tx => [tx.kind, [tx.delta_available, tx.delta_reserved]]));
  assert.deepEqual(movements, {
    reserve: [-price, price],
    [outcome]: outcome === 'settle' ? [0, -price] : [price, -price]
  });
}

async function submit(client, tool = slug, params = colour, files) {
  const idempotencyKey = randomUUID();
  privateLog('Submission key:', idempotencyKey);
  const result = await client.submitJob(tool, { params, files, idempotencyKey });
  assert.equal(result.deduplicated, false);
  privateLog('Job ID:', result.job_id);
  return { ...result, idempotencyKey };
}

async function finish(client, submitted, expected = 'result') {
  const job = await client.waitForJob(submitted.job_id);
  assert.equal(job.state, expected);
  assert.equal(job.id, submitted.job_id);
  await ledger(client, job.id, submitted.price_credits, expected === 'result' ? 'settle' : 'release');
  return job;
}

async function quietWallet(client) {
  const balance = await client.getBalance();
  assert.equal(balance.reserved_credits, 0, 'dedicated wallet must have no outstanding reservations');
  return balance;
}

async function smoke(client) {
  const { tools } = await client.listTools();
  assert.ok(tools.length > 0);
  const tool = await client.getTool(slug);
  assert.equal(tool.id, slug);
  await client.listCreditPacks();
  await client.getBalance();
  await client.listTransactions(1);
  console.log('Commercial tools:', tools.length);
  pass('catalogue, tool discovery, credit packs, authenticated balance and ledger');
}

async function positive(client) {
  const before = await quietWallet(client);
  const tool = await client.getTool(slug);
  const zip = await client.getTool('zip-create');
  assert.equal(tool.input.files.min, 0);
  assert.equal(zip.input.files.min, 1);
  assert.ok(!(zip.input.params.required?.length), 'zip-create requires new parameters');
  assert.ok(before.available_credits >= tool.credits + zip.credits, 'insufficient test budget');
  const s = await submit(client);
  const replay = await client.submitJob(slug, { params: colour, idempotencyKey: s.idempotencyKey });
  assert.equal(replay.job_id, s.job_id);
  assert.equal(replay.deduplicated, true);
  const result = await finish(client, s);
  assert.equal(result.result.metadata.hex, '#336699');
  pass('parameter-only execution, deduplication and exact settlement');
  const key = randomUUID();
  privateLog('ZIP submission key:', key);
  const job = await client.run(zip.id, {
    idempotencyKey: key,
    params: {},
    files: [{ filename: 'hello.txt', data: new Blob(['Hello from the Tooley SDK!\n'], { type: 'text/plain' }) }]
  });
  privateLog('ZIP job ID:', job.id);
  assert.equal(job.state, 'result');
  await ledger(client, job.id, zip.credits, 'settle');
  const { outputs } = await client.listOutputs(job.id);
  assert.equal(outputs.length, 1);
  const download = await client.downloadOutput(job.id, outputs[0].index);
  const bytes = Buffer.from(await new Response(download.body).arrayBuffer());
  assert.equal(bytes.subarray(0, 4).toString('hex'), '504b0304', 'ZIP signature');
  if (download.contentLength !== null) assert.equal(bytes.length, download.contentLength);
  if (outputs[0].bytes !== undefined) assert.equal(bytes.length, outputs[0].bytes);
  if (process.env.TOOLEY_TEST_ZIP_PATH) {
    await writeFile(process.env.TOOLEY_TEST_ZIP_PATH, bytes, { flag: 'wx', mode: 0o600 });
  }
  const after = await client.getBalance();
  assert.equal(before.available_credits - after.available_credits, tool.credits + zip.credits);
  assert.equal(after.reserved_credits, 0);
  pass('multipart upload, run(), output index, streamed ZIP and exact settlement');
}

async function negative(client) {
  const before = await quietWallet(client);
  const tool = await client.getTool(slug);
  assert.ok(before.available_credits >= tool.credits * 2, 'need cover for success and deliberate failure');
  await expectError(() => makeClient('tfk-invalid-test-token').getBalance(), 401, 'J_CREDENTIAL_INVALID');
  pass('invalid credential');
  await assert.rejects(() => makeClient().getBalance(), /API token is required/);
  pass('missing credential');
  await expectError(() => client.getTool('nonexistent-sdk-test-tool'), 404, 'J_TOOL_NOT_COMMERCIAL');
  pass('unknown tool');
  for (const [params, code] of [[{}, 'V_MISSING_PARAM'], [{ ...colour, unexpected: true }, 'V_UNKNOWN_PARAM'], [{ value: 12345 }, 'V_INVALID_PARAM']]) {
    await expectError(() => client.submitJob(slug, { params }), 422, code);
    pass(code);
  }
  sameBalance(before, await client.getBalance());
  pass('validation refusals consumed no credits');
  const s = await submit(client);
  await expectError(() => client.submitJob(slug, { idempotencyKey: s.idempotencyKey, params: { ...colour, value: '#FF0000' } }), 409, 'J_IDEMPOTENCY_CONFLICT');
  pass('conflicting idempotency key');
  await finish(client, s);
  const mid = await client.getBalance();
  assert.equal(before.available_credits - mid.available_credits, tool.credits);
  assert.equal(mid.reserved_credits, 0);
  pass('conflict caused no duplicate charge');
  const badParams = { value: 'not-a-colour', from_format: 'hex' };
  const bad = await submit(client, slug, badParams);
  const failed = await finish(client, bad, 'failed');
  assert.equal(failed.error.code, 'E_BAD_COLOUR');
  assert.equal(failed.error.retryable, false);
  const replay = await client.submitJob(slug, { params: badParams, idempotencyKey: bad.idempotencyKey });
  assert.equal(replay.job_id, bad.job_id);
  assert.equal(replay.state, 'failed');
  assert.equal(replay.deduplicated, true);
  sameBalance(mid, await client.getBalance());
  pass('failed outcome, retryability, replay and full reservation release');
}

async function edge(client) {
  requireConfig(process.env.TOOLEY_EMPTY_API_TOKEN, 'TOOLEY_EMPTY_API_TOKEN required (a separate empty wallet)');
  const empty = makeClient(process.env.TOOLEY_EMPTY_API_TOKEN);
  const ownerBefore = await quietWallet(client);
  const emptyBefore = await quietWallet(empty);
  const secondary = process.env.TOOLEY_SECONDARY_API_TOKEN ? makeClient(process.env.TOOLEY_SECONDARY_API_TOKEN) : empty;
  const secondaryBefore = secondary === empty ? emptyBefore : await quietWallet(secondary);
  const secondaryLedgerBefore = secondary === empty ? null : await secondary.listTransactions(200);
  if (secondary !== empty) {
    assert.notEqual(secondaryBefore.wallet_id, ownerBefore.wallet_id, 'must be distinct wallets');
    assert.notEqual(secondaryBefore.wallet_id, emptyBefore.wallet_id, 'must be distinct wallets');
    assert.ok(secondaryBefore.available_credits > 0, 'secondary wallet must be funded');
  }
  const tool = await client.getTool(slug);
  assert.notEqual(ownerBefore.wallet_id, emptyBefore.wallet_id, 'must be distinct wallets');
  assert.equal(emptyBefore.available_credits, 0, 'second wallet must be empty');
  assert.ok(ownerBefore.available_credits >= tool.credits, 'insufficient test budget');
  assert.ok(tool.retention.result_minutes > 0, 'test requires a positive output retention window');
  const ledgerBefore = await empty.listTransactions(200);
  const key = randomUUID();
  privateLog('Empty-wallet submission key:', key);
  const refusal = await expectError(() => empty.submitJob(slug, { params: colour, idempotencyKey: key }), 402);
  assert.equal(refusal.code, 'J_WALLET_INSUFFICIENT');
  sameBalance(emptyBefore, await empty.getBalance());
  assert.deepEqual(await empty.listTransactions(200), ledgerBefore, 'empty wallet ledger changed');
  pass('insufficient credits rejected without wallet or ledger movement');
  const s = await submit(client);
  const job = await finish(client, s);
  const { outputs } = await client.listOutputs(job.id);
  assert.ok(outputs.length > 0);
  const index = outputs[0].index;
  const download = await client.downloadOutput(job.id, index);
  const bytes = await new Response(download.body).arrayBuffer();
  assert.ok(bytes.byteLength > 0);
  const observed = Date.now();
  const missing = randomUUID().replaceAll('-', '');
  for (const [name, operation] of [
    ['poll', id => secondary.getJob(id)],
    ['output index', id => secondary.listOutputs(id)],
    ['output download', id => secondary.downloadOutput(id, index)],
    ['cancel', id => secondary.cancelJob(id)]
  ]) {
    const unknown = await expectError(() => operation(missing), 404);
    const foreign = await expectError(() => operation(job.id), 404);
    assert.deepEqual(foreign, unknown, `foreign and unknown ${name} differ`);
    pass(`cross-wallet ${name} indistinguishable from unknown job`);
  }
  sameBalance(emptyBefore, await empty.getBalance());
  assert.deepEqual(await empty.listTransactions(200), ledgerBefore);
  if (secondary !== empty) {
    sameBalance(secondaryBefore, await secondary.getBalance());
    assert.deepEqual(await secondary.listTransactions(200), secondaryLedgerBefore);
  }
  const ownerAfter = await client.getBalance();
  assert.equal(ownerBefore.available_credits - ownerAfter.available_credits, tool.credits);
  assert.equal(ownerAfter.reserved_credits, 0);
  pass('owner access and all participating wallets reconciled');
  console.log('Retention minutes:', tool.retention.result_minutes);
  console.log('Run expiry check after:', new Date(observed + tool.retention.result_minutes * 60_000 + 15_000).toISOString());
  privateLog(`npm run test:integration -- expiry ${job.id} ${index}`);
  if (publicLogs) console.log('Expiry follow-up requires a private local edge run.');
}

async function cancel(client) {
  const before = await quietWallet(client);
  const tool = await client.getTool(slug);
  assert.ok(before.available_credits >= tool.credits, 'insufficient test budget');
  const s = await submit(client);
  let cancelled;
  try {
    cancelled = await client.cancelJob(s.job_id);
  } catch (error) {
    if (!(error instanceof TooleyApiError) || error.status !== 409 || error.code !== 'J_NOT_CANCELABLE') throw error;
    const job = await client.waitForJob(s.job_id);
    assert.equal(job.id, s.job_id);
    assert.ok(['result', 'failed'].includes(job.state));
    const settled = job.state === 'result';
    await ledger(client, job.id, s.price_credits, settled ? 'settle' : 'release');
    const after = await client.getBalance();
    assert.equal(before.available_credits - after.available_credits, settled ? s.price_credits : 0);
    assert.equal(after.reserved_credits, 0);
    pass('cancellation refused with HTTP 409 J_NOT_CANCELABLE; terminal outcome and ledger verified');
    console.log('Queued cancellation not exercised: job left the cancellable state window. No retry attempted.');
    return;
  }
  assert.equal(cancelled.id, s.job_id);
  assert.equal(cancelled.state, 'cancelled');
  await finish(client, s, 'cancelled');
  const replay = await client.submitJob(slug, { params: colour, idempotencyKey: s.idempotencyKey });
  assert.equal(replay.job_id, s.job_id);
  assert.equal(replay.state, 'cancelled');
  assert.equal(replay.deduplicated, true);
  sameBalance(before, await client.getBalance());
  pass('queued cancellation, terminal outcome, replay and reservation release');
}

async function expiry(client) {
  const id = process.argv[3];
  const index = Number(process.argv[4] ?? '0');
  assert.ok(id && Number.isSafeInteger(index) && index >= 0, 'provide an existing successful job ID and output index');
  const before = await quietWallet(client);
  const job = await client.getJob(id);
  assert.equal(job.state, 'result', 'successful outcome should survive output expiry');
  await expectError(() => client.downloadOutput(id, index), 410, 'R_EXPIRED');
  await ledger(client, id, job.price_credits, 'settle');
  sameBalance(before, await client.getBalance());
  pass('expired output returns 410, successful outcome remains visible and ledger unchanged');
}

async function main() {
  requireConfig(modes.includes(mode), `Usage: npm run test:integration -- ${modes.join('|')} [job-id] [output-index]`);
  requireConfig(process.env.TOOLEY_API_URL, 'explicit TOOLEY_API_URL required');
  const origin = new URL(process.env.TOOLEY_API_URL).origin;
  if (origin === 'https://api.tooley.work') requireConfig(process.env.TOOLEY_ALLOW_PRODUCTION === '1', 'production requires TOOLEY_ALLOW_PRODUCTION=1');
  requireConfig(process.env.TOOLEY_API_TOKEN, 'TOOLEY_API_TOKEN required');
  const client = makeClient(process.env.TOOLEY_API_TOKEN);
  if (publicLogs) {
    requireConfig(process.env.TOOLEY_SECONDARY_API_TOKEN, 'TOOLEY_SECONDARY_API_TOKEN required');
    requireConfig(process.env.TOOLEY_EMPTY_API_TOKEN, 'TOOLEY_EMPTY_API_TOKEN required');
    const balances = await Promise.all([client, makeClient(process.env.TOOLEY_SECONDARY_API_TOKEN), makeClient(process.env.TOOLEY_EMPTY_API_TOKEN)].map(quietWallet));
    assert.equal(new Set(balances.map(b => b.wallet_id)).size, 3, 'must be distinct wallets');
    assert.ok(balances[0].available_credits > 0, 'insufficient test budget');
    assert.ok(balances[1].available_credits > 0, 'secondary wallet must be funded');
    assert.equal(balances[2].available_credits, 0, 'second wallet must be empty');
  }
  console.log('API:', client.baseUrl, '| Mode:', mode);
  await ({ smoke, positive, negative, edge, cancel, expiry })[mode](client);
  console.log(`${checks} checks passed`);
}

main().catch(error => {
  // Avoid printing response bodies, tokens or assertion actual/expected values.
  if (error instanceof ConfigurationError) console.error(`FAIL: ${error.message}`);
  else if (error instanceof TooleyApiError) console.error(`FAIL: API HTTP ${error.status} ${publicLogs && !/^[A-Z][A-Z0-9_]{0,79}$/.test(error.code ?? '') ? 'unclassified' : error.code}`);
  else if (error instanceof assert.AssertionError) {
    // Assertion messages can include actual/expected data. Print only known safe preconditions.
    const safe = ['secondary wallet must be funded', 'second wallet must be empty', 'must be distinct wallets', 'dedicated wallet must have no outstanding reservations', 'insufficient test budget', 'need cover for success and deliberate failure', 'zip-create requires new parameters', 'test requires a positive output retention window', 'provide an existing successful job ID and output index'];
    console.error('FAIL:', safe.includes(error.message) ? error.message : 'assertion failed', error.stack?.split('\n').find(line => line.includes('test-integration.mjs:'))?.trim() ?? 'unknown location');
  }
  else if (publicLogs) console.error('FAIL: unexpected integration error');
  else console.error('FAIL:', error.name, error.transportCode ?? '');
  if (!publicLogs && error.jobId) console.error('Job ID:', error.jobId);
  if (!publicLogs && error.idempotencyKey) console.error('Submission key:', error.idempotencyKey);
  process.exitCode = 1;
});
