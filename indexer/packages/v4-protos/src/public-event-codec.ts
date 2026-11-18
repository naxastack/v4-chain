import Long from 'long';

import * as btc from './codegen/dydxprotocol/indexer/btc/v1/events';
import * as spot from './codegen/dydxprotocol/indexer/spot/v1/events';

const codecs = {
  spot_account: spot.BusinessAccountEventV1,
  spot_balance: spot.BusinessBalanceEventV1,
  spot_transfer: spot.BusinessTransferEventV1,
  spot_order: spot.SpotOrderEventV1,
  spot_fill: spot.SpotFillEventV1,
  spot_operation_skipped: spot.SpotOperationSkippedEventV1,
  spot_asset_policy: spot.SpotAssetPolicyEventV1,
  spot_market: spot.SpotMarketEventV1,
  btc_address: btc.BTCAddressEventV1,
  btc_deposit: btc.BTCDepositEventV1,
  btc_withdrawal: btc.BTCWithdrawalEventV1,
  btc_bridge_summary: btc.BTCBridgeSummaryEventV1,
} as const;
export type PublicEventSubtype = keyof typeof codecs;
export type PublicEventMessage = ReturnType<(typeof codecs)[PublicEventSubtype]['decode']>;
export function isPublicEventSubtype(subtype: string): subtype is PublicEventSubtype {
  return Object.prototype.hasOwnProperty.call(codecs, subtype);
}
const quantities = new Set(['totalQuantums', 'statefulReservedQuantums', 'amountQuantums', 'quantums', 'subticks', 'totalFilled', 'remainingQuantums', 'baseQuantums', 'quoteQuantums', 'makerFeeQuoteQuantums', 'takerFeeQuoteQuantums', 'totalFilledMaker', 'totalFilledTaker', 'stepBaseQuantums', 'subticksPerTick', 'amountSat', 'creditedAmountSat', 'destinationAmountSat', 'feeSat', 'changeSat', 'burnDeltaSat', 'reserveSat', 'supplySat', 'unissuedSat', 'lockedSat', 'deficitSat']);
// Decode a public v1 event without converting any quantity or epoch to Number.
export function decodePublicEvent(
  subtype: string, version: number, bytes: Uint8Array,
): PublicEventMessage {
  if (!isPublicEventSubtype(subtype)) throw new Error(`Unknown public event ${subtype}`);
  if (version !== 1) throw new Error(`Unsupported public event version ${version}`);
  const message = codecs[subtype].decode(bytes);
  for (const [name, value] of Object.entries(message)) {
    if (!quantities.has(name)) continue;
    if (subtype === 'spot_order' && !(message as spot.SpotOrderEventV1).snapshotAvailable && value === '') continue;
    if ((subtype === 'btc_deposit' || subtype === 'btc_withdrawal') && value === '') continue;
    if (typeof value !== 'string' || !/^(0|[1-9][0-9]*)$/.test(value)) throw new Error(`Invalid public quantity ${name}`);
  }
  if (subtype === 'spot_balance') {
    const balance = message as spot.BusinessBalanceEventV1;
    if (!balance.account?.owner) throw new Error('Missing balance account');
    if (BigInt(balance.statefulReservedQuantums) > BigInt(balance.totalQuantums)) throw new Error('Reservation exceeds balance');
  }
  const account = (a?: spot.AccountRef): boolean => !!a?.owner && a.accountType >= 0 && a.accountType <= 3 && (a.endpointKind === 'subaccount' || ((a.endpointKind === 'bank' || a.endpointKind === 'module') && a.accountType === 0 && a.number === 0));
  const order = (o?: spot.SpotOrderRef): boolean => !!o && account(o.account) && o.account!.accountType === 2 && o.account!.endpointKind === 'subaccount';
  const hash = (s: string): boolean => /^[0-9a-fA-F]{64}$/.test(s);
  let valid = true;
  switch (subtype) {
    case 'spot_account': { const e = message as spot.BusinessAccountEventV1; valid = account(e.account) && !!e.transition; break; }
    case 'spot_balance': { const e = message as spot.BusinessBalanceEventV1; valid = account(e.account) && [2, 3].includes(e.account!.accountType); break; }
    case 'spot_transfer': { const e = message as spot.BusinessTransferEventV1; valid = account(e.sender) && account(e.recipient); break; }
    case 'spot_order': { const e = message as spot.SpotOrderEventV1; valid = order(e.order) && !!e.transition && (e.snapshotAvailable || e.transition === 'removed'); break; }
    case 'spot_fill': { const e = message as spot.SpotFillEventV1; valid = order(e.makerOrder) && order(e.takerOrder); break; }
    case 'spot_operation_skipped': { const e = message as spot.SpotOperationSkippedEventV1; valid = order(e.order) && ['INSUFFICIENT_BALANCE', 'ORDER_EPOCH_MISMATCH', 'ORDER_LIFECYCLE_INVALID', 'MARKET_NOT_TRADABLE', 'ASSET_NOT_TRADABLE', 'FEE_CAP_EXCEEDED', 'QUOTE_NOT_POSITIVE', 'SELLER_NET_QUOTE_NOT_POSITIVE'].includes(e.reason); break; }
    case 'btc_address': { const e = message as btc.BTCAddressEventV1; valid = !!e.owner && !!e.network && !!e.transition && hash(e.genesisHash); break; }
    case 'btc_deposit': { const e = message as btc.BTCDepositEventV1; valid = hash(e.genesisHash) && hash(e.txid) && !!e.transition; break; }
    case 'btc_withdrawal': { const e = message as btc.BTCWithdrawalEventV1; valid = hash(e.requestId) && !!e.owner && !!e.transition && /^(0|[1-9][0-9]*)$/.test(e.burnDeltaSat); break; }
    default: break;
  }
  if (!valid) throw new Error(`Missing or invalid public event identity: ${subtype}`);
  return message;
}

export function publicEventToJSON(subtype: PublicEventSubtype, event: PublicEventMessage): unknown {
  if (!isPublicEventSubtype(subtype)) throw new Error('Unknown public subtype');
  const convert = (value: unknown): unknown => {
    if (Long.isLong(value)) return value.toString();
    if (value instanceof Uint8Array) return Buffer.from(value).toString('base64');
    if (Array.isArray(value)) return value.map(convert);
    if (value && typeof value === 'object') return Object.fromEntries(Object.entries(value).map(([k, v]) => [k, convert(v)]));
    return value;
  };
  return convert(event);
}
export const PUBLIC_EVENT_SUBTYPES = Object.keys(codecs) as PublicEventSubtype[];
