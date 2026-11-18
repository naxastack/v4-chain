import Long from 'long';
import {
 BusinessAccountEventV1, BusinessBalanceEventV1, BusinessTransferEventV1,
 SpotOrderEventV1, SpotFillEventV1, SpotOperationSkippedEventV1,
 SpotAssetPolicyEventV1, SpotMarketEventV1, BTCAddressEventV1,
 BTCDepositEventV1, BTCWithdrawalEventV1, BTCBridgeSummaryEventV1,
 TransferEventV1, OrderFillEventV1, IndexerTendermintEvent,
} from '@dydxprotocol-indexer/v4-protos';
import { indexerTendermintEventToEventProtoWithType } from '../../src/lib/helper';

const account = { owner: 'owner', number: 1, accountType: 2, endpointKind: 'subaccount' };
const order = { account, clientId: 1, orderFlags: 64, clobPairId: 100 };
const cases: [string, Uint8Array][] = [
 ['spot_account', BusinessAccountEventV1.encode(BusinessAccountEventV1.fromPartial({ account, transition: 'created' })).finish()],
 ['spot_balance', BusinessBalanceEventV1.encode(BusinessBalanceEventV1.fromPartial({ account, totalQuantums: '9007199254740993', statefulReservedQuantums: '0' })).finish()],
 ['spot_transfer', BusinessTransferEventV1.encode(BusinessTransferEventV1.fromPartial({ sender: account, recipient: account, amountQuantums: '10' })).finish()],
 ['spot_order', SpotOrderEventV1.encode(SpotOrderEventV1.fromPartial({ order, transition: 'removed' })).finish()],
 ['spot_fill', SpotFillEventV1.encode(SpotFillEventV1.fromPartial({ makerOrder: order, takerOrder: order, baseQuantums: '1', quoteQuantums: '2', makerFeeQuoteQuantums: '0', takerFeeQuoteQuantums: '0', totalFilledMaker: '1', totalFilledTaker: '1' })).finish()],
 ['spot_operation_skipped', SpotOperationSkippedEventV1.encode(SpotOperationSkippedEventV1.fromPartial({ order, reason: 'FEE_CAP_EXCEEDED' })).finish()],
 ['spot_asset_policy', SpotAssetPolicyEventV1.encode(SpotAssetPolicyEventV1.fromPartial({ assetId: 2 })).finish()],
 ['spot_market', SpotMarketEventV1.encode(SpotMarketEventV1.fromPartial({ clobPairId: 100, stepBaseQuantums: '1', subticksPerTick: '1' })).finish()],
 ['btc_address', BTCAddressEventV1.encode(BTCAddressEventV1.fromPartial({ owner: 'owner', network: 'regtest', genesisHash: '0'.repeat(64), transition: 'Registered' })).finish()],
 ['btc_deposit', BTCDepositEventV1.encode(BTCDepositEventV1.fromPartial({ genesisHash: '0'.repeat(64), txid: '1'.repeat(64), transition: 'Observed', amountSat: '1000', creditedAmountSat: '0' })).finish()],
 ['btc_withdrawal', BTCWithdrawalEventV1.encode(BTCWithdrawalEventV1.fromPartial({ requestId: '1'.repeat(64), owner: 'owner', transition: 'Locked', burnDeltaSat: '0' })).finish()],
 ['btc_bridge_summary', BTCBridgeSummaryEventV1.encode(BTCBridgeSummaryEventV1.fromPartial({ reserveSat: '1000', supplySat: '1000', unissuedSat: '0', lockedSat: '0', deficitSat: '0' })).finish()],
];
const envelope = (subtype: string, dataBytes: Uint8Array, version = 1): IndexerTendermintEvent => ({ subtype, dataBytes, version, eventIndex: 0, transactionIndex: 0 });
describe('public event decode compatibility', () => {
 it.each(cases)('decodes %s without changing envelope identity', (subtype, bytes) => {
  const event = envelope(subtype, bytes);
  const decoded = indexerTendermintEventToEventProtoWithType(7, event);
  expect(decoded?.type).toBe(subtype); expect(decoded?.version).toBe(1);
  expect(decoded?.blockEventIndex).toBe(7); expect(decoded?.indexerTendermintEvent).toBe(event);
 });
 it.each([0, 2])('rejects unsupported public version %s', (version) => {
  expect(() => indexerTendermintEventToEventProtoWithType(0, envelope(cases[1][0], cases[1][1], version))).toThrow();
 });
 it('rejects damaged public bytes', () => {
  expect(() => indexerTendermintEventToEventProtoWithType(0, envelope('spot_balance', Uint8Array.from([255])))).toThrow();
 });
 it.each([0, 1])('retains legacy transfer decoding and version fallback %s', (version) => {
  const old = TransferEventV1.fromPartial({ assetId: 0 });
  const result = indexerTendermintEventToEventProtoWithType(1, envelope('transfer', TransferEventV1.encode(old).finish(), version));
  expect(result?.type).toBe('transfer'); expect(result?.version).toBe(1); expect(result?.eventProto).toEqual(old);
 });
});

describe('legacy perpetual fill decoding', () => {
 it.each([0, 1])('retains order_fill v1 payload with envelope version %s', (version) => {
  const fill = OrderFillEventV1.fromPartial({ fillAmount: Long.fromString('9007199254740993', true) });
  const decoded = indexerTendermintEventToEventProtoWithType(3, envelope('order_fill', OrderFillEventV1.encode(fill).finish(), version));
  expect(decoded?.type).toBe('order_fill'); expect(decoded?.version).toBe(1);
  expect(decoded?.eventProto).toEqual(fill);
 });
});
