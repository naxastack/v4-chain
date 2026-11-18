import { execFile } from 'child_process';
import { readFileSync, writeFileSync } from 'fs';
import { promisify } from 'util';

const execute = promisify(execFile);
interface Socket {
  addEventListener(event: string, callback: (event: { data?: unknown }) => void): void,
  send(value: string): void,
  close(): void,
}
interface Config {
  nodeBinary: string, node: string, http: string, ws: string, chainId: string,
  evidence: string,
  steps: {
    name: string, signedFile: string,
    queries: { path: string, query: Record<string, string>, expected: unknown }[],
    bankArgs?: string[], bankExpected?: unknown,
  }[],
}
export async function getJSON(url: string): Promise<Record<string, unknown>> {
  const fetcher = (globalThis as unknown as {
    fetch: (url: string, options: unknown) => Promise<{
      ok: boolean, json: () => Promise<Record<string, unknown>>,
    }>,
  }).fetch;
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), 5000);
  try {
    const result = await fetcher(url, { signal: controller.signal });
    if (!result.ok) throw Error('HTTP_QUERY_FAILED');
    return await result.json();
  } finally { clearTimeout(timeout); }
}
function contains(actual: unknown, expected: unknown): boolean {
  if (expected && typeof expected === 'object') {
    return Object.entries(expected).every(([k, v]) => actual !== null && typeof actual === 'object' &&
      contains((actual as Record<string, unknown>)[k], v));
  }
  return actual === expected;
}
export async function runWorkflow(config: Config): Promise<void> {
  if (!config.nodeBinary.startsWith('/') || !config.steps.length) throw Error('INVALID_CONFIG');
  const evidence: unknown[] = [];
  const save = (): void => {
    writeFileSync(config.evidence, JSON.stringify(evidence, null, 2), { mode: 0o600 });
  };
  const cli = async (args: string[]): Promise<Record<string, unknown>> => {
    const result = await execute(config.nodeBinary, [...args, '--node', config.node, '--output', 'json'],
      { timeout: 30000, maxBuffer: 1024 * 1024 });
    return JSON.parse(result.stdout);
  };
  for (const step of config.steps) {
    const record: Record<string, unknown> = { name: step.name, status: 'started' };
    evidence.push(record); save();
    let socket: Socket | undefined;
    try {
      const response = await cli(['tx', 'broadcast', step.signedFile, '--broadcast-mode', 'sync']);
      record.broadcast = response; save();
      if (String(response.code || '0') !== '0' || typeof response.txhash !== 'string') throw Error('BROADCAST_REJECTED');
      let committed: Record<string, unknown> | undefined;
      const deadline = Date.now() + 120000;
      while (Date.now() < deadline) {
        try {
          const tx = await cli(['query', 'tx', response.txhash]);
          record.lastTxQuery = tx; save();
          if (BigInt(String(tx.height || '0')) > 0n) {
            if (String(tx.code || '0') !== '0') throw Error('DELIVER_TX_FAILED');
            committed = tx; break;
          }
        } catch (error) {
          record.lastTxQueryError = (error as Error).message; save();
          if ((error as Error).message === 'DELIVER_TX_FAILED') throw error;
        }
        await new Promise((resolve) => setTimeout(resolve, 1000));
      }
      if (!committed) throw Error('COMMIT_NOT_OBSERVED');
      record.committed = committed; save();
      const target = String(committed.height);
      const projectionDeadline = Date.now() + 120000;
      let ready = false;
      while (Date.now() < projectionDeadline) {
        const state = await getJSON(`${config.http}/v4/spot/sync?${new URLSearchParams({ chainId: config.chainId, targetHeight: target })}`);
        if (!state.syncing) { ready = true; record.sync = state; break; }
        await new Promise((resolve) => setTimeout(resolve, 1000));
      }
      if (!ready) { record.status = 'sync_incomplete'; throw Error('SYNC_INCOMPLETE_NOT_FUNDS_FAILURE'); }
      const results: unknown[] = []; record.queries = results;
      for (const query of step.queries) {
        if (!query.path.startsWith('/v4/spot/')) throw Error('INVALID_QUERY_PATH');
        const url = `${config.http + query.path}?${new URLSearchParams({ ...query.query, chainId: config.chainId, targetHeight: target })}`;
        const before = await getJSON(url);
        if (!contains(before.data, query.expected)) throw Error('HTTP_ASSERTION_FAILED');
        const WS = (globalThis as unknown as { WebSocket: new (url: string) => Socket }).WebSocket;
        const connection = new WS(config.ws);
        socket = connection;
        const observed = await new Promise<unknown>((resolve, reject) => {
          const timer = setTimeout(() => reject(Error('WS_TIMEOUT')), 10000);
          connection.addEventListener('open', () => connection.send(JSON.stringify({
            type: 'subscribe',
            channel: 'naxa_projection_sync',
            id: JSON.stringify({ chainId: config.chainId, targetHeight: target }),
          })));
          connection.addEventListener('message', (event) => {
            const message = JSON.parse(String(event.data));
            if (message.type === 'error') { clearTimeout(timer); reject(Error('WS_QUERY_FAILED')); }
            if (message.channel === 'naxa_projection_sync' && message.type === 'subscribed') {
              clearTimeout(timer); resolve(message);
            }
          });
          connection.addEventListener('error', () => { clearTimeout(timer); reject(Error('WS_CONNECT_FAILED')); });
        });
        socket.close(); socket = undefined;
        const after = await getJSON(url);
        if (!contains(after.data, query.expected)) throw Error('HTTP_RESNAPSHOT_ASSERTION_FAILED');
        if (JSON.stringify(before.sync) === JSON.stringify(after.sync) &&
          JSON.stringify(before.data) !== JSON.stringify(after.data)) throw Error('SAME_WATERMARK_DATA_CONFLICT');
        results.push({ before, notification: observed, after }); save();
      }
      if (step.bankArgs) {
        if (step.bankArgs[0] !== 'query' || step.bankArgs[1] !== 'bank') throw Error('BANK_QUERY_ONLY');
        record.bank = await cli(step.bankArgs);
        if (step.bankExpected === undefined || !contains(record.bank, step.bankExpected)) {
          throw Error('BANK_ASSERTION_FAILED');
        }
      }
      record.status = 'passed'; save();
    } catch (error) {
      record.error = (error as Error).message; save(); throw error;
    } finally { socket?.close(); }
  }
}
if (require.main === module) {
  runWorkflow(JSON.parse(readFileSync(process.argv[2], 'utf8'))).catch((error) => {
    process.stderr.write(`${String(error.message)}\n`); process.exitCode = 1;
  });
}
