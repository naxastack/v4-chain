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
describe('T02 public projection real PostgreSQL', () => {
  beforeAll(async () => { await dbHelpers.migrate(); await createPostgresFunctions(); });
  beforeEach(async () => { await storeHelpers.rawQuery('truncate blocks,transactions,tendermint_events,assets,subaccounts,transfers,markets,spot_accounts cascade', {}); });
  afterEach(async () => { await storeHelpers.rawQuery('truncate blocks,transactions,tendermint_events,assets,subaccounts,transfers,markets,spot_accounts cascade', {}); });
  afterAll(async () => { await dbHelpers.teardown(); });
  it('B01 rejects a duplicate whole block without adding a second fact', async () => {
    await project(1, [account(), transfer(), transfer()]);
    expect(await rows('spot_transfers')).toHaveLength(2);
    await expect(project(1, [account(), transfer(), transfer()])).rejects.toThrow();
    expect(await rows('spot_transfers')).toHaveLength(2);
  });
  it('B03 sees earlier account creation, rejects missing or conflicting types atomically', async () => {
    await project(1, [account(), balance()]);
    expect((await rows('spot_asset_positions'))[0].orderEpoch).toBe('18446744073709551615');
    await expect(project(2, [account(b), ['spot_balance', { ...balance()[1], account: { ...b, accountType: 3 } }]])).rejects.toThrow();
    expect(await rows('spot_accounts')).toHaveLength(1);
    await storeHelpers.rawQuery('truncate blocks,transactions,tendermint_events,assets,subaccounts,transfers,markets,spot_accounts cascade', {});
    await expect(project(1, [balance(), account()])).rejects.toThrow();
    expect(await rows('blocks')).toHaveLength(0);
  });
  it('B04 keeps all eight operation skip reasons out of fills and balances', async () => {
    const reasons = ['INSUFFICIENT_BALANCE', 'ORDER_EPOCH_MISMATCH', 'ORDER_LIFECYCLE_INVALID', 'MARKET_NOT_TRADABLE', 'ASSET_NOT_TRADABLE', 'FEE_CAP_EXCEEDED', 'QUOTE_NOT_POSITIVE', 'SELLER_NET_QUOTE_NOT_POSITIVE'];
    await project(1, [account(), ...reasons.map((reason): Input => ['spot_operation_skipped', { order, reason }])]);
    expect(await rows('spot_operation_skips')).toHaveLength(8);
    expect(await rows('spot_fills')).toHaveLength(0);
    expect(await rows('spot_asset_positions')).toHaveLength(0);
  });
  it('B05/B07/B11 preserves maker facts and fees without recomputing balances or publishing trades', async () => {
    const result = await project(1, [account(), account(b), fill(), fill(), ['spot_transfer', { ...transfer()[1], reason: 'fee' }], balance('79')]);
    expect(await rows('spot_fills')).toHaveLength(2);
    expect((await rows('spot_asset_positions'))[0].totalQuantums).toBe('79');
    expect(await rows('fills')).toHaveLength(0);
    expect(await rows('candles')).toHaveLength(0);
    expect(result.tradeMessages).toHaveLength(0);
    expect(result.candleMessages).toHaveLength(0);
    expect(result.vulcanMessages).toHaveLength(0);
    expect(result.subaccountMessages).toHaveLength(0);
  });
  it('B06 keeps legacy perpetual transfers while excluding business endpoints', async () => {
    const funding = {
      owner: 'funding-owner', number: 1, accountType: 3, endpointKind: 'subaccount',
    };
    const perp = {
      owner: 'perp-owner', number: 0, accountType: 1, endpointKind: 'subaccount',
    };
    const id = (x: any) => ({ owner: x.owner, number: x.number });
    await project(0, [['market', defaultMarketCreate], ['asset', defaultAssetCreateEvent]]);
    await project(1, [account(funding),
      ['transfer', {
        sender: { address: 'wallet' }, recipient: { subaccountId: id(perp) }, assetId: 0, amount: '100',
      }],
      ['transfer', {
        sender: { address: 'wallet' }, recipient: { subaccountId: id(funding) }, assetId: 0, amount: '10',
      }],
      ['spot_transfer', {
        sender: bank, recipient: funding, assetId: 0, amountQuantums: '10', reason: 'deposit', legacyTransferEmitted: true,
      }],
      ['transfer', {
        sender: { subaccountId: id(funding) }, recipient: { subaccountId: id(perp) }, assetId: 0, amount: '5',
      }],
      ['spot_transfer', {
        sender: funding, recipient: perp, assetId: 0, amountQuantums: '5', reason: 'transfer', legacyTransferEmitted: true,
      }],
    ]);
    expect(await rows('transfers')).toHaveLength(2);
    expect(await rows('spot_transfers')).toHaveLength(2);
    const accounts = await rows('subaccounts');
    expect(accounts.every((x: any) => x.address !== 'funding-owner')).toBe(true);
    expect(accounts.some((x: any) => x.address === 'perp-owner')).toBe(true);
  });
  it('B08 keeps historical issuance and per-event burn, never adding summary to flows', async () => {
    const deposit = {
      genesisHash: hash, txid: hash, vout: 0, recipient: 'alice', amountSat: '100', creditedAmountSat: '100', creditPresent: true, active: true, transition: 'credited',
    };
    const withdrawal = {
      requestId: hash, owner: 'alice', transition: 'settled', burnDeltaSat: '20', destinationAmountSat: '19', feeSat: '1', changeSat: '80',
    };
    await project(1, [['btc_deposit', deposit], ['btc_withdrawal', withdrawal], ['btc_bridge_summary', {
      reserveSat: '80', supplySat: '80', unissuedSat: '0', lockedSat: '0', deficitSat: '0',
    }]]);
    await project(2, [['btc_deposit', { ...deposit, active: false, transition: 'inactive' }], ['btc_withdrawal', { ...withdrawal, transition: 'restored', burnDeltaSat: '0' }]]);
    expect((await rows('btc_deposits'))[0].creditedAmountSat).toBe('100');
    expect((await rows('btc_withdrawals'))[0].burnDeltaSat).toBeUndefined();
    expect((await rows('btc_withdrawal_events')).map((x: any) => x.burnDeltaSat).sort()).toEqual(['0', '20']);
    expect((await rows('btc_bridge_summary_current'))[0].supplySat).toBe('80');
  });
  it('B09 rolls back the whole block for bad quantities and unknown versions', async () => {
    await expect(project(1, [account(), balance('01')])).rejects.toThrow();
    expect(await rows('blocks')).toHaveLength(0);
    await expect(project(1, [account(), ['spot_balance', balance()[1], 2]])).rejects.toThrow();
    expect(await rows('spot_accounts')).toHaveLength(0);
  });
  it('B09 rejects unsupported source subtypes before advancing a block', async () => {
    const value = block(1, [account()]); value.events[0].subtype = 'future_event';
    await expect(projectBlock(value)).rejects.toThrow(/Unsupported/);
    expect(await rows('blocks')).toHaveLength(0);
  });
  it('B10 rebuilds the same rows from the same ordered blocks', async () => {
    const inputs = [account(), transfer(), balance()];
    await project(1, inputs); const first = await rows('spot_asset_positions');
    await storeHelpers.rawQuery('truncate blocks,transactions,tendermint_events,assets,subaccounts,transfers,markets,spot_accounts cascade', {}); await project(1, inputs);
    expect(await rows('spot_asset_positions')).toEqual(first);
  });
  it('updates known order remaining quantity from cumulative fill facts', async () => {
    await project(1, [account(), account(b), ['spot_order', {
      order, side: 1, quantums: '10', subticks: '50', totalFilled: '0', remainingQuantums: '10', transition: 'placed', snapshotAvailable: true,
    }], fill()]);
    const current = (await rows('spot_orders'))[0];
    expect(current.totalFilled).toBe('2'); expect(current.remainingQuantums).toBe('8');
  });
  it('preserves full order snapshot when applying a removal tombstone', async () => {
    await project(1, [account(), ['spot_order', {
      order, side: 1, quantums: '10', subticks: '50', totalFilled: '0', remainingQuantums: '10', transition: 'placed', snapshotAvailable: true,
    }]]);
    await project(2, [['spot_order', {
      order, transition: 'removed', reason: 'canceled', snapshotAvailable: false,
    }]]);
    const value = (await rows('spot_orders'))[0];
    expect(value.quantums).toBe('10'); expect(value.transition).toBe('removed');
  });
  it('keeps multiple pending addresses separate and finalizes the same owner row', async () => {
    const pending = {
      owner: 'alice', network: 'regtest', genesisHash: hash, address: '', transition: 'Requested',
    };
    await project(1, [['btc_address', pending], ['btc_address', { ...pending, owner: 'bob' }]]);
    expect(await rows('btc_addresses')).toHaveLength(2);
    await project(2, [['btc_address', { ...pending, address: 'bcrt1fixed', transition: 'Registered' }]]);
    expect(await rows('btc_addresses')).toHaveLength(2);
    await expect(project(3, [['btc_address', {
      ...pending, owner: 'bob', address: 'bcrt1fixed', transition: 'Registered',
    }]])).rejects.toThrow();
    expect((await rows('btc_addresses')).find((x:any) => x.owner === 'alice').address).toBe('bcrt1fixed');
  });
  it('processes BEGIN_BLOCK account facts before transaction balances', async () => {
    const value = block(1, [balance(), account()]);
    value.events[1].transactionIndex = undefined;
    value.events[1].blockEvent = protos.IndexerTendermintEvent_BlockEvent.BLOCK_EVENT_BEGIN_BLOCK;
    value.events[1].eventIndex = 0;
    await projectBlock(value);
    expect((await rows('spot_asset_positions'))[0].totalQuantums).toBe('100');
  });
  it('projects policy, market and address without creating perpetual rows', async () => {
    await project(1, [
      ['spot_asset_policy', { assetId: 1, policyVersion: '1', lifecycleVersion: '1' }],
      ['spot_market', {
        clobPairId: 100, baseAssetId: 1, quoteAssetId: 0, stepBaseQuantums: '1', subticksPerTick: '1',
      }],
      ['btc_address', {
        owner: 'alice', network: 'regtest', genesisHash: hash, address: 'bcrt1test', transition: 'registered', initialKeyEpoch: '1',
      }],
    ]);
    expect(await rows('spot_markets')).toHaveLength(1);
    expect(await rows('btc_addresses')).toHaveLength(1);
    expect(await rows('orders')).toHaveLength(0);
  });
  it('consumes one SPOT open and rolls back a perpetual account event', async () => {
    const perp = {
      owner: 'perp-only', number: 0, accountType: 1, endpointKind: 'subaccount',
    };
    await project(1, [account()]);
    const created = await rows('spot_accounts');
    expect(created).toHaveLength(1);
    expect(created[0].owner).toBe('alice');
    expect(String(created[0].number)).toBe('2');
    expect(String(created[0].accountType)).toBe('2');
    await project(2, [account()]);
    expect(await rows('spot_accounts')).toHaveLength(1);
    await expect(project(3, [account(perp)])).rejects.toThrow(/Invalid business account/);
    expect(await rows('spot_accounts')).toHaveLength(1);
    expect((await rows('spot_accounts'))[0].owner).toBe('alice');
    expect(await rows('blocks')).toHaveLength(2);
  });
});
