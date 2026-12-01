import type { ToolParams, Tool, ToolList, JobSubmission, Job, OutputIndex, WalletBalance, WalletTransactions, CreditPackList, CheckoutRequest, CheckoutCreated, Purchase, RedeemRequest, RedeemResponse } from './schema.cjs';
export type * from './schema.cjs';
export const DEFAULT_API_ORIGIN = 'https://api.tooley.work';
export const API_CONTRACT_VERSION = '1.3.0';
export interface ClientOptions {
  apiToken?: string;
  baseUrl?: string;
  timeoutMs?: number;
  fetch?: typeof globalThis.fetch;
}
export interface RequestOptions { signal?: AbortSignal; }
export interface Upload { data: Blob; filename: string; }
export interface SubmitOptions extends RequestOptions { params?: ToolParams; files?: readonly Upload[]; idempotencyKey?: string; }
export interface WaitOptions extends RequestOptions { intervalMs?: number; timeoutMs?: number; }
export interface RunOptions extends SubmitOptions { wait?: WaitOptions; }
export interface Download { body: ReadableStream<Uint8Array>; contentType: string | null; contentDisposition: string | null; contentLength: number | null; }
export class TooleyError extends Error {
  idempotencyKey?: string;
  jobId?: string;
  constructor(message: string) { super(message); this.name = new.target.name; }
}
export class TooleyApiError extends TooleyError {
  constructor(public readonly status: number, public readonly code: string, message: string, public readonly retryAfterMs?: number) { super(message); }
}
// Only expose recognised transport codes, never arbitrary exception messages or causes.
const transportCodes = new Set([
  'ENOTFOUND', 'EAI_AGAIN', 'ECONNREFUSED', 'ECONNRESET', 'ETIMEDOUT',
  'UND_ERR_CONNECT_TIMEOUT', 'UND_ERR_HEADERS_TIMEOUT', 'UND_ERR_BODY_TIMEOUT',
  'UND_ERR_SOCKET', 'CERT_HAS_EXPIRED', 'UNABLE_TO_VERIFY_LEAF_SIGNATURE',
  'SELF_SIGNED_CERT_IN_CHAIN', 'DEPTH_ZERO_SELF_SIGNED_CERT', 'ERR_TLS_CERT_ALTNAME_INVALID'
]);
function transportCode(error: unknown): string | undefined {
  // A custom fetch implementation may throw arbitrary objects (including getters).
  try {
    for (const value of [error, (error as { cause?: unknown } | null)?.cause]) {
      const code = (value as { code?: unknown } | null)?.code;
      if (typeof code === 'string' && transportCodes.has(code)) return code;
    }
  } catch { /* Diagnostics must not replace the original failure. */ }
  return undefined;
}
export class TooleyTransportError extends TooleyError {
  constructor(message: string, public readonly transportCode?: string) { super(message); }
}
export class TooleyProtocolError extends TooleyError {}
export class TooleyTimeoutError extends TooleyError {
  constructor(message: string, jobId?: string) { super(message); this.jobId = jobId; }
}
export class TooleyAbortedError extends TooleyError {}
function positive(value: number, name: string): number {
  if (!Number.isSafeInteger(value) || value < 1 || value > 2_147_483_647) throw new RangeError(`${name} must be a positive integer <= 2147483647`);
  return value;
}
function segment(value: string): string {
  if (!value || value === '.' || value === '..') throw new TypeError('Invalid path identifier');
  return encodeURIComponent(value);
}
function origin(value: string): string {
  const url = new URL(value);
  if (url.protocol !== 'https:' || url.username || url.password || url.search || url.hash || url.pathname !== '/') throw new TypeError('baseUrl must be an HTTPS origin');
  return url.origin;
}
function retryAfter(value: string | null): number | undefined {
  if (value === null) return undefined;
  if (/^\d+$/.test(value)) {
    const ms = Number(value) * 1000;
    return Number.isSafeInteger(ms) ? ms : undefined;
  }
  const date = Date.parse(value);
  return Number.isFinite(date) ? Math.max(0, date - Date.now()) : undefined;
}
function sleep(ms: number, signal?: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    if (signal?.aborted) { reject(new TooleyAbortedError('Polling aborted')); return; }
    const onAbort = () => { clearTimeout(timer); reject(new TooleyAbortedError('Polling aborted')); };
    const timer = setTimeout(() => { signal?.removeEventListener('abort', onAbort); resolve(); }, ms);
    signal?.addEventListener('abort', onAbort, { once: true });
  });
}
const active = new Set(['validated', 'queued', 'running']);
const terminal = new Set(['result', 'failed', 'cancelled']);
export class TooleyClient {
  readonly #baseUrl: string;
  get baseUrl(): string { return this.#baseUrl; }
  readonly #apiToken?: string;
  readonly #timeoutMs: number;
  readonly #fetch: typeof globalThis.fetch;
  constructor(options: ClientOptions = {}) {
    const runtime = globalThis as typeof globalThis & { process?: { versions?: { node?: string } } };
    if (!runtime.process?.versions?.node) throw new TooleyError('This SDK requires a server-side Node.js runtime');
    this.#baseUrl = origin(options.baseUrl ?? DEFAULT_API_ORIGIN);
    if (options.apiToken !== undefined && (!options.apiToken || /\s/.test(options.apiToken))) throw new TypeError('Invalid API token');
    this.#apiToken = options.apiToken;
    this.#timeoutMs = positive(options.timeoutMs ?? 60_000, 'timeoutMs');
    this.#fetch = options.fetch ?? globalThis.fetch.bind(globalThis);
  }
  async #request(path: string, method: 'GET' | 'POST', auth: boolean, options: RequestOptions = {}, body?: BodyInit, headers?: Record<string, string>): Promise<Response> {
    if (auth && !this.#apiToken) throw new TooleyError('An API token is required');
    const deadline = AbortSignal.timeout(this.#timeoutMs);
    const signal = options.signal ? AbortSignal.any([options.signal, deadline]) : deadline;
    const requestHeaders = new Headers(headers);
    if (auth) requestHeaders.set('Authorization', `Bearer ${this.#apiToken}`);
    let response: Response;
    try {
      response = await this.#fetch(`${this.#baseUrl}${path}`, { method, headers: requestHeaders, body, signal, redirect: 'error', cache: 'no-store' });
    } catch (error) {
      if (options.signal?.aborted) throw new TooleyAbortedError('Request aborted');
      if (deadline.aborted) throw new TooleyTimeoutError('Request timed out');
      throw new TooleyTransportError('Could not complete Tooley API request', transportCode(error));
    }
    if (!response.ok) {
      let data: unknown;
      try { data = await response.json(); } catch { /* Non-JSON edge failures use a safe fallback. */ }
      const parsed = typeof data === 'object' && data !== null ? data as Record<string, unknown> : {};
      const code = response.headers.get('X-Error-Code') ?? (typeof parsed.code === 'string' ? parsed.code : 'HTTP_ERROR');
      // Do not surface arbitrary response bodies, particularly proxy errors or secrets.
      const safe = typeof parsed.message === 'string' && typeof parsed.code === 'string' && parsed.code === code;
      const message = safe && !(this.#apiToken && parsed.message!.toString().includes(this.#apiToken)) ? String(parsed.message) : `Tooley API returned HTTP ${response.status}`;
      throw new TooleyApiError(response.status, code, message, retryAfter(response.headers.get('Retry-After')));
    }
    return response;
  }
  async #json<T>(path: string, method: 'GET' | 'POST', auth: boolean, options?: RequestOptions, body?: BodyInit, headers?: Record<string, string>): Promise<T> {
    const response = await this.#request(path, method, auth, options, body, { Accept: 'application/json', ...headers });
    try { return await response.json() as T; }
    catch { if (options?.signal?.aborted) throw new TooleyAbortedError('Request aborted'); throw new TooleyProtocolError('Could not read Tooley JSON response'); }
  }
  listTools(options?: RequestOptions): Promise<ToolList> { return this.#json('/v1/tools', 'GET', false, options); }
  getTool(slug: string, options?: RequestOptions): Promise<Tool> { return this.#json(`/v1/tools/${segment(slug)}`, 'GET', false, options); }
  async submitJob(slug: string, options: SubmitOptions = {}): Promise<JobSubmission> {
    const key = options.idempotencyKey ?? crypto.randomUUID();
    if (!key || key.length > 200 || /[^\x21-\x7e]/.test(key)) throw new TypeError('Invalid idempotency key');
    const params = options.params ?? {};
    if (typeof params !== 'object' || params === null || Array.isArray(params)) throw new TypeError('params must be an object');
    let body: BodyInit;
    const headers: Record<string, string> = { 'Idempotency-Key': key };
    if (options.files?.length) {
      const form = new FormData();
      for (const file of options.files) form.append('files', file.data, file.filename);
      form.append('params', JSON.stringify(params));
      body = form;
    } else {
      body = JSON.stringify(params);
      headers['Content-Type'] = 'application/json';
    }
    try { return await this.#json(`/v1/tools/${segment(slug)}/jobs`, 'POST', true, options, body, headers); }
    catch (error) { if (error instanceof TooleyError) error.idempotencyKey = key; throw error; }
  }
  getJob(jobId: string, options?: RequestOptions): Promise<Job> { return this.#json(`/v1/jobs/${segment(jobId)}`, 'GET', true, options); }
  cancelJob(jobId: string, options?: RequestOptions): Promise<Job> { return this.#json(`/v1/jobs/${segment(jobId)}/cancel`, 'POST', true, options); }
  async waitForJob(jobId: string, options: WaitOptions = {}): Promise<Job> {
    const interval = positive(options.intervalMs ?? 1000, 'intervalMs');
    const timeout = positive(options.timeoutMs ?? 300_000, 'timeoutMs');
    const deadline = AbortSignal.timeout(timeout);
    const signal = options.signal ? AbortSignal.any([options.signal, deadline]) : deadline;
    const started = performance.now();
    try {
      for (;;) {
        let delay = interval;
        try {
          const job = await this.getJob(jobId, { signal });
          if (terminal.has(job.state)) return job;
          if (!active.has(job.state)) throw new TooleyProtocolError('Unknown job state');
        } catch (error) {
          if (!(error instanceof TooleyApiError) || error.status !== 429) throw error;
          delay = Math.max(interval, error.retryAfterMs ?? interval);
        }
        if (delay >= timeout - (performance.now() - started)) throw new TooleyTimeoutError('Polling deadline reached before the next permitted attempt', jobId);
        await sleep(delay, signal);
      }
    } catch (error) {
      if (options.signal?.aborted) {
        const aborted = new TooleyAbortedError('Polling aborted; the job may still be running');
        aborted.jobId = jobId;
        throw aborted;
      }
      if (deadline.aborted) throw new TooleyTimeoutError('Polling timed out; the job may still be running', jobId);
      if (error instanceof TooleyError) error.jobId = jobId;
      throw error;
    }
  }
  async run(slug: string, options: RunOptions = {}): Promise<Job> {
    const submission = await this.submitJob(slug, options);
    const signals = [options.signal, options.wait?.signal].filter((s): s is AbortSignal => s !== undefined);
    try { return await this.waitForJob(submission.job_id, { ...options.wait, signal: signals.length ? AbortSignal.any(signals) : undefined }); }
    catch (error) { if (error instanceof TooleyError) error.jobId = submission.job_id; throw error; }
  }
  listOutputs(jobId: string, options?: RequestOptions): Promise<OutputIndex> { return this.#json(`/v1/jobs/${segment(jobId)}/outputs`, 'GET', true, options); }
  async downloadOutput(jobId: string, index: number, options?: RequestOptions): Promise<Download> {
    if (!Number.isSafeInteger(index) || index < 0) throw new TypeError('Output index must be a non-negative integer');
    const response = await this.#request(`/v1/jobs/${segment(jobId)}/outputs/${index}`, 'GET', true, options);
    if (!response.body) throw new TooleyProtocolError('Output response has no body');
    const length = response.headers.get('Content-Length');
    return { body: response.body, contentType: response.headers.get('Content-Type'), contentDisposition: response.headers.get('Content-Disposition'), contentLength: length !== null && /^\d+$/.test(length) && Number.isSafeInteger(Number(length)) ? Number(length) : null };
  }
  getBalance(options?: RequestOptions): Promise<WalletBalance> { return this.#json('/v1/wallet/balance', 'GET', true, options); }
  listTransactions(limit?: number, options?: RequestOptions): Promise<WalletTransactions> {
    if (limit !== undefined && (!Number.isInteger(limit) || limit < 1 || limit > 200)) throw new RangeError('limit must be between 1 and 200');
    return this.#json(`/v1/wallet/transactions${limit === undefined ? '' : `?limit=${limit}`}`, 'GET', true, options);
  }
  listCreditPacks(options?: RequestOptions): Promise<CreditPackList> { return this.#json('/v1/credit-packs', 'GET', false, options); }
  startCheckout(packId: string, request: CheckoutRequest, options?: RequestOptions): Promise<CheckoutCreated> {
    return this.#json(`/v1/credit-packs/${segment(packId)}/checkout`, 'POST', false, options, JSON.stringify(request), { 'Content-Type': 'application/json' });
  }
  getPurchase(purchaseId: string, options?: RequestOptions): Promise<Purchase> { return this.#json(`/v1/purchases/${segment(purchaseId)}`, 'GET', false, options); }
  redeemRetrieval(request: RedeemRequest, options?: RequestOptions): Promise<RedeemResponse> {
    return this.#json('/v1/retrieval/redeem', 'POST', false, options, JSON.stringify(request), { 'Content-Type': 'application/json' });
  }
}
