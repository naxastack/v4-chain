import { createHash } from 'crypto';

import * as proto from '@dydxprotocol-indexer/v4-protos';

import { projectionKeys } from './collect';
import { canonicalKey, normalizeRow } from './normalize';
import { AuditError, Row } from './types';

export type SourceRecord = {
  height: number, chain: string, blockHash: string, digest: string, payload: string,
};
const tableFor: Record<string, string> = {
  spot_account: 'spot_accounts', spot_balance: 'spot_asset_positions', spot_order: 'spot_orders', spot_fill: 'spot_fills', spot_transfer: 'spot_transfers', spot_operation_skipped: 'spot_operation_skips', spot_asset_policy: 'spot_asset_policies', spot_market: 'spot_markets', btc_address: 'btc_addresses', btc_deposit: 'btc_deposits', btc_withdrawal: 'btc_withdrawals', btc_bridge_summary: 'btc_bridge_summary_current',
};
export function referenceProjection(
  records: SourceRecord[], chain: string, height: string, columns: Record<string, string[]>,
): Record<string, Row[]> {
  const states: Record<string, Map<string, Row>> = Object.fromEntries(
    Object.keys(projectionKeys).map((t) => [t, new Map()]),
  );
  const seen = new Map<number, string>();
  const put = (table: string, row: Row, sticky = false): void => {
    const keys = projectionKeys[table as keyof typeof projectionKeys] as readonly string[];
    const key = canonicalKey(row, [...keys]); const prior = states[table].get(key);
    const result: Row = Object.fromEntries(columns[table].map((k) => [k, row[k] === undefined || (row[k] === '' && (/Sat$|Quantums$/.test(k) || ['quantums', 'subticks', 'totalFilled', 'totalFilledMaker', 'totalFilledTaker'].includes(k))) ? null : row[k]]));
    if (sticky && prior) {
      result.amountSat = prior.amountSat;
      if ('burnDeltaSat' in prior) result.burnDeltaSat = prior.burnDeltaSat;
    }
    states[table].set(key, result);
  };
  for (const record of [...records].sort((a, b) => a.height - b.height)) {
    if (BigInt(record.height) > BigInt(height)) continue;
    const payload = Buffer.from(record.payload, 'base64');
    if (!/^[a-f0-9]{64}$/i.test(record.blockHash) || record.chain !== chain || createHash('sha256').update(payload).digest('hex') !== record.digest) throw new AuditError('SOURCE', 'SOURCE: envelope identity');
    if (seen.has(record.height)) { if (seen.get(record.height) !== record.digest) throw new AuditError('SOURCE', 'SOURCE: conflicting duplicate'); continue; }
    seen.set(record.height, record.digest);
    const block = proto.IndexerTendermintBlock.decode(payload);
    if (block.height !== record.height) throw new AuditError('SOURCE', 'SOURCE: height mismatch');
    for (const event of block.events) {
      const table = tableFor[event.subtype]; if (!table) continue;
      const decoded = proto.decodePublicEvent(event.subtype, event.version, event.dataBytes);
      const d = normalizeRow(decoded) as Row;
      if (event.subtype === 'btc_address') {
        d.script = Buffer.from((decoded as { script: Uint8Array }).script).toString('base64');
      }
      const eid = Buffer.alloc(12);
      let transaction: number | undefined;
      if (event.transactionIndex !== undefined) transaction = event.transactionIndex;
      else if (event.blockEvent === 1) transaction = -2;
      else if (event.blockEvent === 2) transaction = -1;
      if (transaction === undefined) throw new AuditError('SOURCE', 'SOURCE: event ordering missing');
      eid.writeUInt32BE(record.height, 0);
      eid.writeUInt32BE(transaction + 2, 4);
      eid.writeUInt32BE(event.eventIndex, 8);
      let row = {
        ...d, eventId: eid.toString('hex'), lastEventId: eid.toString('hex'), id: 'current',
      } as Row;
      if (['spot_account', 'spot_balance'].includes(event.subtype)) row = { ...row, ...d.account as Row };
      if (['spot_order', 'spot_operation_skipped'].includes(event.subtype)) row = { ...row, ...d.order as Row, ...(d.order as Row).account as Row };
      if (event.subtype === 'spot_order' && !d.snapshotAvailable) {
        const key = canonicalKey(row, [...projectionKeys.spot_orders]);
        const old = states.spot_orders.get(key);
        if (!old) throw new AuditError('SOURCE', 'SOURCE: tombstone without placement');
        for (const k of ['side', 'quantums', 'subticks', 'totalFilled', 'remainingQuantums', 'goodTilBlockTime', 'orderEpoch', 'maxTradingFeePpm']) row[k] = old[k];
      }
      if (event.subtype === 'spot_fill') {
        for (const [ref, cumulative] of [
          [d.makerOrder, d.totalFilledMaker], [d.takerOrder, d.totalFilledTaker],
        ]) {
          const order = ref as Row;
          const key = canonicalKey(
            { ...order, ...order.account as Row }, [...projectionKeys.spot_orders],
          );
          const old = states.spot_orders.get(key);
          if (old) { old.totalFilled = cumulative; old.remainingQuantums = (BigInt(String(old.quantums)) - BigInt(String(cumulative))).toString(); old.lastEventId = eid.toString('hex'); }
        }
      }
      if (event.subtype === 'btc_deposit') {
        const prior = states.btc_deposits.get(canonicalKey(row, [...projectionKeys.btc_deposits]));
        if (prior?.creditPresent) {
          row.creditPresent = true;
          row.creditedAmountSat = prior.creditedAmountSat;
        }
        put('btc_deposit_events', row);
      }
      if (event.subtype === 'btc_withdrawal') put('btc_withdrawal_events', row);
      if (event.subtype === 'btc_bridge_summary') put('btc_bridge_summaries', row);
      put(table, row, event.subtype === 'btc_withdrawal');
    }
  }
  const heights = [...seen.keys()].filter((h) => h > 0).sort((a, b) => a - b);
  if (!heights.length || heights[0] !== 1 || String(heights[heights.length - 1]) !== height || heights.some((h, i) => i > 0 && h !== heights[i - 1] + 1)) throw new AuditError('SOURCE', 'SOURCE: incomplete committed prefix', 4);
  return Object.fromEntries(Object.entries(states).map(
    ([table, rows]) => [table, [...rows.values()]],
  ));
}
