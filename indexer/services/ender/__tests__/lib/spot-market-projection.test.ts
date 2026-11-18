import { defaultAssetCreateEvent, defaultMarketCreate } from '../helpers/constants';
import { dbHelpers, Transaction, storeHelpers } from '@dydxprotocol-indexer/postgres';
import * as protos from '@dydxprotocol-indexer/v4-protos';
import { BlockProcessor } from '../../src/lib/block-processor';
import { createPostgresFunctions } from '../../src/helpers/postgres/postgres-functions';

jest.mock('../../src/helpers/redis/redis-controller', () => ({ redisClient: {}, connect: jest.fn() }));
const codecs: Record<string, any> = {
  transfer: protos.TransferEventV1,
  asset: protos.AssetCreateEventV1,
  market: protos.MarketEventV1,
  spot_account: protos.BusinessAccountEventV1,
  spot_balance: protos.BusinessBalanceEventV1,
  spot_transfer: protos.BusinessTransferEventV1,
  spot_order: protos.SpotOrderEventV1,
  spot_fill: protos.SpotFillEventV1,
  spot_operation_skipped: protos.SpotOperationSkippedEventV1,
  spot_asset_policy: protos.SpotAssetPolicyEventV1,
  spot_market: protos.SpotMarketEventV1,
  btc_address: protos.BTCAddressEventV1,
  btc_deposit: protos.BTCDepositEventV1,
  btc_withdrawal: protos.BTCWithdrawalEventV1,
  btc_bridge_summary: protos.BTCBridgeSummaryEventV1,
};
const a = {
  owner: 'alice', number: 2, accountType: 2, endpointKind: 'subaccount',
};
const b = {
  owner: 'bob', number: 2, accountType: 2, endpointKind: 'subaccount',
};
const bank = {
  owner: 'wallet', number: 0, accountType: 0, endpointKind: 'bank',
};
const order = {
  account: a, clientId: 10, orderFlags: 64, clobPairId: 100,
};
const other = { ...order, account: b, clientId: 11 };
const hash = 'ab'.repeat(32);
type Input = [string, any, number?];
const account = (ref = a): Input => ['spot_account', { account: ref, transition: 'created' }];
const balance = (total = '100'): Input => ['spot_balance', {
  account: a, assetId: 0, totalQuantums: total, statefulReservedQuantums: '0', orderEpoch: '18446744073709551615',
}];
const transfer = (): Input => ['spot_transfer', {
  sender: bank, recipient: a, assetId: 0, amountQuantums: '10', reason: 'deposit', legacyTransferEmitted: true,
}];
const fill = (): Input => ['spot_fill', {
  makerOrder: order, takerOrder: other, baseAssetId: 1, quoteAssetId: 0, baseQuantums: '2', quoteQuantums: '20', makerFeeQuoteQuantums: '1', takerFeeQuoteQuantums: '1', totalFilledMaker: '2', totalFilledTaker: '2', tradingFeePpm: 10,
}];
function block(height: number, inputs: Input[]) {
  return protos.IndexerTendermintBlock.fromPartial({
    height,
    time: new Date('2026-11-13T00:00:00Z'),
    txHashes: [`hash-${height}`],
    events: inputs.map(([subtype, data, version], eventIndex) => ({
      subtype,
      version: version ?? 1,
      transactionIndex: 0,
      eventIndex,
      dataBytes: codecs[subtype].encode(codecs[subtype].fromPartial(data)).finish(),
    })),
  });
}
async function projectBlock(value: protos.IndexerTendermintBlock) {
  const txId = await Transaction.start();
  try {
    const result = await new BlockProcessor(value, txId, '0').process();
    await Transaction.commit(txId);
    return result;
  } catch (e) { await Transaction.rollback(txId); throw e; }
}
async function project(height: number, inputs: Input[]) {
  return projectBlock(block(height, inputs));
}
async function rows(table: string) {
  return (await storeHelpers.rawQuery('select * from ??', { bindings: [table] })).rows;
}

describe('T05 same-transaction public market projection',()=>{
 beforeAll(async()=>{process.env.NAXA_SPOT_MARKET_ENABLED='1';process.env.NAXA_SPOT_CHAIN_ID='t05-ender-contract';await dbHelpers.migrate();await createPostgresFunctions();});
 beforeEach(async()=>{await storeHelpers.rawQuery('TRUNCATE blocks,transactions,tendermint_events,assets,subaccounts,transfers,markets,spot_accounts,spot_market_projection_state,spot_public_trades,spot_candles,spot_market_changes CASCADE',{});});
 afterAll(async()=>{delete process.env.NAXA_SPOT_MARKET_ENABLED;delete process.env.NAXA_SPOT_CHAIN_ID;await dbHelpers.teardown();});
 it('M06 eight rejected operations cannot create a public trade or candle',async()=>{
  const reasons=['INSUFFICIENT_BALANCE','ORDER_EPOCH_MISMATCH','ORDER_LIFECYCLE_INVALID','MARKET_NOT_TRADABLE','ASSET_NOT_TRADABLE','FEE_CAP_EXCEEDED','QUOTE_NOT_POSITIVE','SELLER_NET_QUOTE_NOT_POSITIVE'];
  const result=await project(1,[account(),...reasons.map((reason):Input=>['spot_operation_skipped',{order,reason}])]);
  expect(await rows('spot_operation_skips')).toHaveLength(8);expect(await rows('spot_fills')).toHaveLength(0);expect(await rows('spot_public_trades')).toHaveLength(0);expect(await rows('spot_candles')).toHaveLength(0);expect(result.tradeMessages).toHaveLength(0);
 });
 it('M05/M07/M08 committed source fill derives exactly one tape row and seven candles',async()=>{
  const result=await project(1,[account(),account(b),fill()]);expect(await rows('spot_fills')).toHaveLength(1);const tape=await rows('spot_public_trades');expect(tape).toHaveLength(1);expect(tape[0].payload.baseQuantums).toBe('2');expect(tape[0].payload.quoteQuantums).toBe('20');expect(tape[0].payload.makerFeeQuoteQuantums).toBe('1');expect(await rows('spot_candles')).toHaveLength(7);expect(await rows('fills')).toHaveLength(0);expect(await rows('candles')).toHaveLength(0);expect(result.tradeMessages).toHaveLength(0);expect(result.candleMessages).toHaveLength(0);expect(result.vulcanMessages).toHaveLength(0);
 });
 it('M19 failure in a derived candle rolls back the entire Ender block and source fill',async()=>{
  await storeHelpers.rawQuery("CREATE FUNCTION t05_reject_candle() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'T05_CANDLE_FAILURE'; END $$; CREATE TRIGGER t05_reject_candle BEFORE INSERT ON spot_candles FOR EACH ROW EXECUTE PROCEDURE t05_reject_candle()",{});
  try{await expect(project(1,[account(),account(b),fill()])).rejects.toThrow('T05_CANDLE_FAILURE');for(const table of ['blocks','spot_accounts','spot_fills','spot_public_trades','spot_candles','spot_market_changes'])expect(await rows(table)).toHaveLength(0);}finally{await storeHelpers.rawQuery('DROP TRIGGER t05_reject_candle ON spot_candles; DROP FUNCTION t05_reject_candle()',{});}
 });
});
