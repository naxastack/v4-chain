import { BusinessBalanceEventV1, IndexerTendermintBlock } from '@dydxprotocol-indexer/v4-protos';
import { BlockProcessor } from '../../src/lib/block-processor';

jest.mock('../../src/helpers/redis/redis-controller', () => ({ redisClient: {}, connect: jest.fn() }));
it('rejects an unregistered public-event version before processing it', async () => {
  const value = BusinessBalanceEventV1.fromPartial({ account: { owner: 'owner', accountType: 2, endpointKind: 'subaccount' }, totalQuantums: '10', statefulReservedQuantums: '0' });
  const block = IndexerTendermintBlock.fromPartial({
    txHashes: ['hash'],
    events: [{
      subtype: 'spot_balance', version: 2, transactionIndex: 0, eventIndex: 0, dataBytes: BusinessBalanceEventV1.encode(value).finish(),
    }],
  });
  await expect(new BlockProcessor(block, 1, '0').process()).rejects.toThrow(/Unsupported public event version/);
});
