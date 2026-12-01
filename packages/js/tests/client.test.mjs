import test from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { TooleyClient, TooleyApiError, TooleyTransportError, TooleyTimeoutError, TooleyProtocolError, TooleyAbortedError, DEFAULT_API_ORIGIN } from '@kelcode/tooley';
const require = createRequire(import.meta.url);
const json = (body, status = 200, headers = {}) => Response.json(body, { status, headers });
const token = 'tfk-test-only';
function fixture(handler) {
  const calls = [];
  const client = new TooleyClient({ apiToken: token, fetch: async (url, options) => {
    calls.push({url, ...options});
    return handler(url, options, calls.length);
  }});
  return {client, calls};
}
test('ESM and CommonJS share the same implementation', () => assert.equal(require('@kelcode/tooley').TooleyClient, TooleyClient));
test('catalogue discovery is public and escapes path segments', async () => {
  const {client,calls} = fixture(() => json({tools: []}));
  assert.deepEqual(await client.listTools(), {tools: []});
  await client.getTool('a/b');
  assert.equal(calls[0].url, `${DEFAULT_API_ORIGIN}/v1/tools`);
  assert.equal(calls[1].url, `${DEFAULT_API_ORIGIN}/v1/tools/a%2Fb`);
  assert.equal(calls[0].headers.get('Authorization'), null);
});
test('protected calls fail without token, without network', async () => {
  const client = new TooleyClient({fetch: () => assert.fail('network call')});
  await assert.rejects(client.getBalance(), /API token is required/);
});
test('origin must be HTTPS without credentials, path or query', () => {
  for (const baseUrl of ['http://localhost', 'https://u:p@example.com', 'https://example.com/foo', 'https://example.com/?q=1']) assert.throws(() => new TooleyClient({baseUrl}), TypeError);
});
test('flat JSON submission with an explicit idempotency key', async () => {
  const {client,calls} = fixture(() => json({job_id:'j',state:'queued'},202));
  await client.submitJob('colour-convert', {params:{value:'#336699'},idempotencyKey:'key'});
  assert.equal(calls[0].headers.get('Authorization'), `Bearer ${token}`);
  assert.equal(calls[0].headers.get('Idempotency-Key'),'key');
  assert.equal(calls[0].headers.get('Content-Type'),'application/json');
  assert.deepEqual(JSON.parse(calls[0].body), {value:'#336699'});
  assert.equal(calls[0].redirect,'error');
});
test('multipart submission uses repeated files and one params JSON field', async () => {
  const {client,calls} = fixture(() => json({job_id:'j'},202));
  await client.submitJob('pdf-merge',{files:[{data:new Blob(['one']),filename:'one.pdf'},{data:new Blob(['two']),filename:'two.pdf'}],params:{sort:false}});
  const form = calls[0].body;
  assert.deepEqual(form.getAll('files').map(f=>f.name),['one.pdf','two.pdf']);
  assert.equal(await form.getAll('files')[1].text(),'two');
  assert.deepEqual(JSON.parse(form.get('params')),{sort:false});
  assert.equal(calls[0].headers.get('Content-Type'),null);
  assert.ok(calls[0].headers.get('Idempotency-Key'));
});
test('ambiguous submission fails once and exposes its key for caller-controlled replay', async () => {
  const {client,calls} = fixture(() => {throw new Error(token);});
  await assert.rejects(client.submitJob('a'), e => e instanceof TooleyTransportError && !!e.idempotencyKey && !e.message.includes(token));
  assert.equal(calls.length,1);
});
test('idempotent replay 200 is accepted and 409 is not retried', async () => {
  const {client,calls} = fixture((_u,_o,n)=>n===1?json({deduplicated:true}):json({code:'J_CONFLICT',message:'Conflict'},409));
  assert.equal((await client.submitJob('a',{idempotencyKey:'same'})).deduplicated,true);
  await assert.rejects(client.submitJob('a',{idempotencyKey:'same'}), e=>e instanceof TooleyApiError&&e.status===409&&e.idempotencyKey==='same');
  assert.equal(calls.length,2);
});
test('insufficient credits preserve API status and code; no retry', async () => {
  const {client,calls} = fixture(()=>json({code:'J_CREDITS',message:'Insufficient credits'},402,{'X-Error-Code':'J_CREDITS'}));
  await assert.rejects(client.submitJob('a'),e=>e instanceof TooleyApiError&&e.status===402&&e.code==='J_CREDITS');
  assert.equal(calls.length,1);
});
test('run submits once and polls to terminal result',async()=>{
  const {client,calls}=fixture((_u,_o,n)=>json(n===1?{job_id:'j',state:'queued'}:n===2?{id:'j',state:'running'}:{id:'j',state:'result',result:{metadata:{ok:true}}}));
  assert.equal((await client.run('a',{wait:{intervalMs:1}})).state,'result');
  assert.deepEqual(calls.map(x=>x.method),['POST','GET','GET']);
});
for (const state of ['failed','cancelled']) test(`wait returns terminal ${state} without resubmitting`,async()=>{
  const {client,calls}=fixture(()=>json({id:'j',state}));
  assert.equal((await client.waitForJob('j')).state,state);
  assert.equal(calls.length,1);
});
test('polling honours Retry-After and does not poll beyond deadline',async()=>{
  const {client,calls}=fixture(()=>json({code:'R_RATE_LIMIT',message:'Wait'},429,{'Retry-After':'60'}));
  await assert.rejects(client.waitForJob('j',{timeoutMs:50}),e=>e instanceof TooleyTimeoutError&&e.jobId==='j');
  assert.equal(calls.length,1);
});
test('polling can recover from a 429',async()=>{
  const {client,calls}=fixture((_u,_o,n)=>n===1?json({code:'R_RATE_LIMIT',message:'Wait'},429,{'Retry-After':'0'}):json({state:'result'}));
  assert.equal((await client.waitForJob('j',{intervalMs:1})).state,'result');
  assert.equal(calls.length,2);
});
test('unknown job states fail closed',async()=>{
  const {client}=fixture(()=>json({state:token}));
  await assert.rejects(client.waitForJob('j'), e => e instanceof TooleyProtocolError && e.jobId === 'j' && !e.message.includes(token));
});
test('abort stops polling without cancelling server-side job',async()=>{
  const controller=new AbortController();
  const {client,calls}=fixture(()=>{controller.abort();return json({state:'queued'});});
  await assert.rejects(client.waitForJob('j',{signal:controller.signal}), e => e instanceof TooleyAbortedError && e.jobId === 'j');
  assert.equal(calls.length,1);
});
test('binary download is streamed, not JSON parsed',async()=>{
  const {client,calls}=fixture(()=>new Response(new Uint8Array([0,255,7]),{headers:{'Content-Type':'application/octet-stream','Content-Length':'3','Content-Disposition':'attachment; filename="out.bin"'}}));
  const download=await client.downloadOutput('j',0);
  assert.deepEqual(new Uint8Array(await new Response(download.body).arrayBuffer()),new Uint8Array([0,255,7]));
  assert.equal(download.contentLength,3);
  assert.equal(calls[0].url,`${DEFAULT_API_ORIGIN}/v1/jobs/j/outputs/0`);
});
test('download expiry preserves the stable API error',async()=>{
  const {client}=fixture(()=>json({code:'R_EXPIRED',message:'Expired'},410));
  await assert.rejects(client.downloadOutput('j',0),e=>e instanceof TooleyApiError&&e.code==='R_EXPIRED'&&e.status===410);
});
test('remaining operations use correct methods, paths and auth',async()=>{
  const {client,calls}=fixture(()=>json({}));
  await client.cancelJob('j'); await client.listOutputs('j'); await client.getBalance(); await client.listTransactions(10); await client.listCreditPacks();
  await client.startCheckout('pack',{email:'a@example.com',email_confirmation:'a@example.com',ack:'explicit acknowledgement'});
  await client.getPurchase('p-example'); await client.redeemRetrieval({retrieval_id:'r',secret:'test'});
  assert.deepEqual(calls.map(c=>[c.method,new URL(c.url).pathname+new URL(c.url).search,!!c.headers.get('Authorization')]),[
    ['POST','/v1/jobs/j/cancel',true],['GET','/v1/jobs/j/outputs',true],['GET','/v1/wallet/balance',true],['GET','/v1/wallet/transactions?limit=10',true],['GET','/v1/credit-packs',false],['POST','/v1/credit-packs/pack/checkout',false],['GET','/v1/purchases/p-example',false],['POST','/v1/retrieval/redeem',false]
  ]);
  assert.equal(JSON.parse(calls[5].body).ack,'explicit acknowledgement');
  assert.deepEqual(JSON.parse(calls[7].body),{retrieval_id:'r',secret:'test'});
});
test('proxy errors do not disclose raw HTML or credential',async()=>{
  const {client}=fixture(()=>new Response(`<html>${token}</html>`,{status:502}));
  await assert.rejects(client.getBalance(), e=>e instanceof TooleyApiError&&!e.message.includes(token)&&e.status===502);
});

test('transport diagnostics expose recognised codes without retaining raw exceptions', async () => {
  const cause = Object.assign(new Error(token), {code: 'ENOTFOUND'});
  const {client} = fixture(() => { throw new TypeError(token, {cause}); });
  await assert.rejects(client.getBalance(), e => e instanceof TooleyTransportError &&
    e.transportCode === 'ENOTFOUND' && e.cause === undefined && !e.message.includes(token));
});
test('transport diagnostics reject arbitrary codes and hostile getters', async () => {
  for (const failure of [{code: token}, {get cause() { throw new Error(token); }}]) {
    const {client} = fixture(() => { throw failure; });
    await assert.rejects(client.getBalance(), e => e instanceof TooleyTransportError &&
      e.transportCode === undefined && e.cause === undefined && !e.message.includes(token));
  }
});
test('direct polling errors retain the known job ID', async () => {
  const {client} = fixture(() => { throw new Error('network'); });
  await assert.rejects(client.waitForJob('j'), e => e instanceof TooleyTransportError && e.jobId === 'j');
});
