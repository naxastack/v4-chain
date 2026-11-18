import { Rpc } from "../../helpers";
import * as _m0 from "protobufjs/minimal";
import { QueryClient, createProtobufRpcClient } from "@cosmjs/stargate";
import { QueryGetClobPairRequest, QueryClobPairResponse, QueryAllClobPairRequest, QueryClobPairAllResponse, MevNodeToNodeCalculationRequest, MevNodeToNodeCalculationResponse, QueryEquityTierLimitConfigurationRequest, QueryEquityTierLimitConfigurationResponse, QueryBlockRateLimitConfigurationRequest, QueryBlockRateLimitConfigurationResponse, QueryLiquidationsConfigurationRequest, QueryLiquidationsConfigurationResponse, QuerySpotResourceParamsRequest, QuerySpotResourceParamsResponse, QueryStatefulSpotReservationRequest, QueryStatefulSpotReservationResponse, QuerySpotStatefulOrdersByClobPairRequest, QuerySpotStatefulOrdersByClobPairResponse, QuerySpotPairLifecycleRequest, QuerySpotPairLifecycleResponse, QuerySpotDelistCursorRequest, QuerySpotDelistCursorResponse, QueryOrderFillAmountRequest, QueryOrderFillAmountResponse, QueryStatefulOrderRequest, QueryStatefulOrderResponse, QueryNextClobPairIdRequest, QueryNextClobPairIdResponse, QueryLeverageRequest, QueryLeverageResponse, StreamOrderbookUpdatesRequest, StreamOrderbookUpdatesResponse } from "./query";
/** Query defines the gRPC querier service. */

export interface Query {
  /** Queries a ClobPair by id. */
  clobPair(request: QueryGetClobPairRequest): Promise<QueryClobPairResponse>;
  /** Queries a list of ClobPair items. */

  clobPairAll(request?: QueryAllClobPairRequest): Promise<QueryClobPairAllResponse>;
  /** Runs the MEV node <> node calculation with the provided parameters. */

  mevNodeToNodeCalculation(request: MevNodeToNodeCalculationRequest): Promise<MevNodeToNodeCalculationResponse>;
  /** Queries EquityTierLimitConfiguration. */

  equityTierLimitConfiguration(request?: QueryEquityTierLimitConfigurationRequest): Promise<QueryEquityTierLimitConfigurationResponse>;
  /** Queries BlockRateLimitConfiguration. */

  blockRateLimitConfiguration(request?: QueryBlockRateLimitConfigurationRequest): Promise<QueryBlockRateLimitConfigurationResponse>;
  /** Queries LiquidationsConfiguration. */

  liquidationsConfiguration(request?: QueryLiquidationsConfigurationRequest): Promise<QueryLiquidationsConfigurationResponse>;
  /** Queries the spot resource parameters. */

  spotResourceParams(request?: QuerySpotResourceParamsRequest): Promise<QuerySpotResourceParamsResponse>;
  /** Queries the reservation owned by one spot long-term order. */

  statefulSpotReservation(request: QueryStatefulSpotReservationRequest): Promise<QueryStatefulSpotReservationResponse>;
  /** Queries active spot long-term order ids for one CLOB pair. */

  spotStatefulOrdersByClobPair(request: QuerySpotStatefulOrdersByClobPairRequest): Promise<QuerySpotStatefulOrdersByClobPairResponse>;
  /** Queries the pause source and final-settlement flag for one Spot pair. */

  spotPairLifecycle(request: QuerySpotPairLifecycleRequest): Promise<QuerySpotPairLifecycleResponse>;
  /** Queries the long-term delist cursor for one Spot pair. */

  spotDelistCursor(request: QuerySpotDelistCursorRequest): Promise<QuerySpotDelistCursorResponse>;
  /** Queries the current filled base quantums for one order. */

  orderFillAmount(request: QueryOrderFillAmountRequest): Promise<QueryOrderFillAmountResponse>;
  /** Queries the stateful order for a given order id. */

  statefulOrder(request: QueryStatefulOrderRequest): Promise<QueryStatefulOrderResponse>;
  /** Queries the next clob pair id. */

  nextClobPairId(request?: QueryNextClobPairIdRequest): Promise<QueryNextClobPairIdResponse>;
  /** Queries leverage for a subaccount. */

  leverage(request: QueryLeverageRequest): Promise<QueryLeverageResponse>;
  /**
   * Streams orderbook updates. Updates contain orderbook data
   * such as order placements, updates, and fills.
   */

  streamOrderbookUpdates(request: StreamOrderbookUpdatesRequest): Promise<StreamOrderbookUpdatesResponse>;
}
export class QueryClientImpl implements Query {
  private readonly rpc: Rpc;

  constructor(rpc: Rpc) {
    this.rpc = rpc;
    this.clobPair = this.clobPair.bind(this);
    this.clobPairAll = this.clobPairAll.bind(this);
    this.mevNodeToNodeCalculation = this.mevNodeToNodeCalculation.bind(this);
    this.equityTierLimitConfiguration = this.equityTierLimitConfiguration.bind(this);
    this.blockRateLimitConfiguration = this.blockRateLimitConfiguration.bind(this);
    this.liquidationsConfiguration = this.liquidationsConfiguration.bind(this);
    this.spotResourceParams = this.spotResourceParams.bind(this);
    this.statefulSpotReservation = this.statefulSpotReservation.bind(this);
    this.spotStatefulOrdersByClobPair = this.spotStatefulOrdersByClobPair.bind(this);
    this.spotPairLifecycle = this.spotPairLifecycle.bind(this);
    this.spotDelistCursor = this.spotDelistCursor.bind(this);
    this.orderFillAmount = this.orderFillAmount.bind(this);
    this.statefulOrder = this.statefulOrder.bind(this);
    this.nextClobPairId = this.nextClobPairId.bind(this);
    this.leverage = this.leverage.bind(this);
    this.streamOrderbookUpdates = this.streamOrderbookUpdates.bind(this);
  }

  clobPair(request: QueryGetClobPairRequest): Promise<QueryClobPairResponse> {
    const data = QueryGetClobPairRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.clob.Query", "ClobPair", data);
    return promise.then(data => QueryClobPairResponse.decode(new _m0.Reader(data)));
  }

  clobPairAll(request: QueryAllClobPairRequest = {
    pagination: undefined
  }): Promise<QueryClobPairAllResponse> {
    const data = QueryAllClobPairRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.clob.Query", "ClobPairAll", data);
    return promise.then(data => QueryClobPairAllResponse.decode(new _m0.Reader(data)));
  }

  mevNodeToNodeCalculation(request: MevNodeToNodeCalculationRequest): Promise<MevNodeToNodeCalculationResponse> {
    const data = MevNodeToNodeCalculationRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.clob.Query", "MevNodeToNodeCalculation", data);
    return promise.then(data => MevNodeToNodeCalculationResponse.decode(new _m0.Reader(data)));
  }

  equityTierLimitConfiguration(request: QueryEquityTierLimitConfigurationRequest = {}): Promise<QueryEquityTierLimitConfigurationResponse> {
    const data = QueryEquityTierLimitConfigurationRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.clob.Query", "EquityTierLimitConfiguration", data);
    return promise.then(data => QueryEquityTierLimitConfigurationResponse.decode(new _m0.Reader(data)));
  }

  blockRateLimitConfiguration(request: QueryBlockRateLimitConfigurationRequest = {}): Promise<QueryBlockRateLimitConfigurationResponse> {
    const data = QueryBlockRateLimitConfigurationRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.clob.Query", "BlockRateLimitConfiguration", data);
    return promise.then(data => QueryBlockRateLimitConfigurationResponse.decode(new _m0.Reader(data)));
  }

  liquidationsConfiguration(request: QueryLiquidationsConfigurationRequest = {}): Promise<QueryLiquidationsConfigurationResponse> {
    const data = QueryLiquidationsConfigurationRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.clob.Query", "LiquidationsConfiguration", data);
    return promise.then(data => QueryLiquidationsConfigurationResponse.decode(new _m0.Reader(data)));
  }

  spotResourceParams(request: QuerySpotResourceParamsRequest = {}): Promise<QuerySpotResourceParamsResponse> {
    const data = QuerySpotResourceParamsRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.clob.Query", "SpotResourceParams", data);
    return promise.then(data => QuerySpotResourceParamsResponse.decode(new _m0.Reader(data)));
  }

  statefulSpotReservation(request: QueryStatefulSpotReservationRequest): Promise<QueryStatefulSpotReservationResponse> {
    const data = QueryStatefulSpotReservationRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.clob.Query", "StatefulSpotReservation", data);
    return promise.then(data => QueryStatefulSpotReservationResponse.decode(new _m0.Reader(data)));
  }

  spotStatefulOrdersByClobPair(request: QuerySpotStatefulOrdersByClobPairRequest): Promise<QuerySpotStatefulOrdersByClobPairResponse> {
    const data = QuerySpotStatefulOrdersByClobPairRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.clob.Query", "SpotStatefulOrdersByClobPair", data);
    return promise.then(data => QuerySpotStatefulOrdersByClobPairResponse.decode(new _m0.Reader(data)));
  }

  spotPairLifecycle(request: QuerySpotPairLifecycleRequest): Promise<QuerySpotPairLifecycleResponse> {
    const data = QuerySpotPairLifecycleRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.clob.Query", "SpotPairLifecycle", data);
    return promise.then(data => QuerySpotPairLifecycleResponse.decode(new _m0.Reader(data)));
  }

  spotDelistCursor(request: QuerySpotDelistCursorRequest): Promise<QuerySpotDelistCursorResponse> {
    const data = QuerySpotDelistCursorRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.clob.Query", "SpotDelistCursor", data);
    return promise.then(data => QuerySpotDelistCursorResponse.decode(new _m0.Reader(data)));
  }

  orderFillAmount(request: QueryOrderFillAmountRequest): Promise<QueryOrderFillAmountResponse> {
    const data = QueryOrderFillAmountRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.clob.Query", "OrderFillAmount", data);
    return promise.then(data => QueryOrderFillAmountResponse.decode(new _m0.Reader(data)));
  }

  statefulOrder(request: QueryStatefulOrderRequest): Promise<QueryStatefulOrderResponse> {
    const data = QueryStatefulOrderRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.clob.Query", "StatefulOrder", data);
    return promise.then(data => QueryStatefulOrderResponse.decode(new _m0.Reader(data)));
  }

  nextClobPairId(request: QueryNextClobPairIdRequest = {}): Promise<QueryNextClobPairIdResponse> {
    const data = QueryNextClobPairIdRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.clob.Query", "NextClobPairId", data);
    return promise.then(data => QueryNextClobPairIdResponse.decode(new _m0.Reader(data)));
  }

  leverage(request: QueryLeverageRequest): Promise<QueryLeverageResponse> {
    const data = QueryLeverageRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.clob.Query", "Leverage", data);
    return promise.then(data => QueryLeverageResponse.decode(new _m0.Reader(data)));
  }

  streamOrderbookUpdates(request: StreamOrderbookUpdatesRequest): Promise<StreamOrderbookUpdatesResponse> {
    const data = StreamOrderbookUpdatesRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.clob.Query", "StreamOrderbookUpdates", data);
    return promise.then(data => StreamOrderbookUpdatesResponse.decode(new _m0.Reader(data)));
  }

}
export const createRpcQueryExtension = (base: QueryClient) => {
  const rpc = createProtobufRpcClient(base);
  const queryService = new QueryClientImpl(rpc);
  return {
    clobPair(request: QueryGetClobPairRequest): Promise<QueryClobPairResponse> {
      return queryService.clobPair(request);
    },

    clobPairAll(request?: QueryAllClobPairRequest): Promise<QueryClobPairAllResponse> {
      return queryService.clobPairAll(request);
    },

    mevNodeToNodeCalculation(request: MevNodeToNodeCalculationRequest): Promise<MevNodeToNodeCalculationResponse> {
      return queryService.mevNodeToNodeCalculation(request);
    },

    equityTierLimitConfiguration(request?: QueryEquityTierLimitConfigurationRequest): Promise<QueryEquityTierLimitConfigurationResponse> {
      return queryService.equityTierLimitConfiguration(request);
    },

    blockRateLimitConfiguration(request?: QueryBlockRateLimitConfigurationRequest): Promise<QueryBlockRateLimitConfigurationResponse> {
      return queryService.blockRateLimitConfiguration(request);
    },

    liquidationsConfiguration(request?: QueryLiquidationsConfigurationRequest): Promise<QueryLiquidationsConfigurationResponse> {
      return queryService.liquidationsConfiguration(request);
    },

    spotResourceParams(request?: QuerySpotResourceParamsRequest): Promise<QuerySpotResourceParamsResponse> {
      return queryService.spotResourceParams(request);
    },

    statefulSpotReservation(request: QueryStatefulSpotReservationRequest): Promise<QueryStatefulSpotReservationResponse> {
      return queryService.statefulSpotReservation(request);
    },

    spotStatefulOrdersByClobPair(request: QuerySpotStatefulOrdersByClobPairRequest): Promise<QuerySpotStatefulOrdersByClobPairResponse> {
      return queryService.spotStatefulOrdersByClobPair(request);
    },

    spotPairLifecycle(request: QuerySpotPairLifecycleRequest): Promise<QuerySpotPairLifecycleResponse> {
      return queryService.spotPairLifecycle(request);
    },

    spotDelistCursor(request: QuerySpotDelistCursorRequest): Promise<QuerySpotDelistCursorResponse> {
      return queryService.spotDelistCursor(request);
    },

    orderFillAmount(request: QueryOrderFillAmountRequest): Promise<QueryOrderFillAmountResponse> {
      return queryService.orderFillAmount(request);
    },

    statefulOrder(request: QueryStatefulOrderRequest): Promise<QueryStatefulOrderResponse> {
      return queryService.statefulOrder(request);
    },

    nextClobPairId(request?: QueryNextClobPairIdRequest): Promise<QueryNextClobPairIdResponse> {
      return queryService.nextClobPairId(request);
    },

    leverage(request: QueryLeverageRequest): Promise<QueryLeverageResponse> {
      return queryService.leverage(request);
    },

    streamOrderbookUpdates(request: StreamOrderbookUpdatesRequest): Promise<StreamOrderbookUpdatesResponse> {
      return queryService.streamOrderbookUpdates(request);
    }

  };
};