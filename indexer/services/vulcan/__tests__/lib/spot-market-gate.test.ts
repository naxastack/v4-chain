import { SpotMarketCatalog, perpetualMarketRefresher } from '@dydxprotocol-indexer/postgres';
import { createKafkaMessage } from '@dydxprotocol-indexer/kafka';
import { OffChainUpdateV1 } from '@dydxprotocol-indexer/v4-protos';
import { redisTestConstants } from '@dydxprotocol-indexer/redis';
import { onMessage } from '../../src/lib/on-message';
import { OrderPlaceHandler } from '../../src/handlers/order-place-handler';
jest.mock('../../src/handlers/order-place-handler');
describe('T05 verified spot message isolation',()=>{
 const handle=jest.fn();
 beforeEach(()=>{process.env.NAXA_SPOT_CHAIN_ID='t05-gate';(OrderPlaceHandler as jest.Mock).mockReturnValue({handleUpdate:handle});jest.spyOn(perpetualMarketRefresher,'getPerpetualMarketFromClobPairId').mockReturnValue(undefined);});
 afterEach(()=>{delete process.env.NAXA_SPOT_CHAIN_ID;jest.restoreAllMocks();jest.clearAllMocks();});
 const message=()=>createKafkaMessage(Buffer.from(OffChainUpdateV1.encode(redisTestConstants.orderPlace).finish()));
 it('verified spot never enters legacy order handlers',async()=>{const lookup=jest.spyOn(SpotMarketCatalog,'resolveSpotMarket').mockResolvedValue({source:'verified_genesis'});await onMessage(message());expect(lookup).toHaveBeenCalled();expect(OrderPlaceHandler).not.toHaveBeenCalled();});
 it('known perpetual keeps its original handler without querying spot catalog',async()=>{(perpetualMarketRefresher.getPerpetualMarketFromClobPairId as jest.Mock).mockReturnValue({});const lookup=jest.spyOn(SpotMarketCatalog,'resolveSpotMarket');await onMessage(message());expect(lookup).not.toHaveBeenCalled();expect(handle).toHaveBeenCalledTimes(1);});
 it('unverifiable unknown market fails instead of polluting perpetual orderbook',async()=>{jest.spyOn(SpotMarketCatalog,'resolveSpotMarket').mockRejectedValue(Error('UNVERIFIED_SOURCE'));await expect(onMessage(message())).rejects.toThrow('UNVERIFIED_SOURCE');expect(OrderPlaceHandler).not.toHaveBeenCalled();});
});
