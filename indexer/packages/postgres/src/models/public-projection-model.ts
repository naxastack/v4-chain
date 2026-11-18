import { Model } from 'objection';

export const PUBLIC_PROJECTION_KEYS = {
  spot_accounts: [
    'owner',
    'number',
  ],
  spot_asset_positions: [
    'owner',
    'number',
    'assetId',
  ],
  spot_transfers: [
    'eventId',
  ],
  spot_orders: [
    'owner',
    'number',
    'clientId',
    'orderFlags',
    'clobPairId',
  ],
  spot_fills: [
    'eventId',
  ],
  spot_operation_skips: [
    'eventId',
  ],
  spot_asset_policies: [
    'assetId',
  ],
  spot_markets: [
    'clobPairId',
  ],
  btc_addresses: [
    'network',
    'genesisHash',
    'owner',
  ],
  btc_deposits: [
    'genesisHash',
    'txid',
    'vout',
  ],
  btc_withdrawals: [
    'requestId',
  ],
  btc_withdrawal_events: [
    'eventId',
  ],
  btc_deposit_events: [
    'eventId',
  ],
  btc_bridge_summaries: [
    'eventId',
  ],
  btc_bridge_summary_current: [
    'id',
  ],
} as const;
export type PublicProjectionTable = keyof typeof PUBLIC_PROJECTION_KEYS;
export function publicProjectionModel(table: PublicProjectionTable): typeof Model {
  if (!Object.prototype.hasOwnProperty.call(PUBLIC_PROJECTION_KEYS, table)) throw new Error('Unknown public projection table');
  return class extends Model {
    static get tableName(): string { return table; }
    static get idColumn(): string[] { return [...PUBLIC_PROJECTION_KEYS[table]]; }
  };
}
