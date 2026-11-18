import { setPaginationParams } from "../../helpers";
import { LCDClient } from "@osmonauts/lcd";
import { QueryGetClobPairRequest, QueryClobPairResponseSDKType, QueryAllClobPairRequest, QueryClobPairAllResponseSDKType, QueryEquityTierLimitConfigurationRequest, QueryEquityTierLimitConfigurationResponseSDKType, QueryBlockRateLimitConfigurationRequest, QueryBlockRateLimitConfigurationResponseSDKType, QueryLiquidationsConfigurationRequest, QueryLiquidationsConfigurationResponseSDKType, QuerySpotResourceParamsRequest, QuerySpotResourceParamsResponseSDKType, QueryStatefulSpotReservationRequest, QueryStatefulSpotReservationResponseSDKType, QuerySpotStatefulOrdersByClobPairRequest, QuerySpotStatefulOrdersByClobPairResponseSDKType, QuerySpotPairLifecycleRequest, QuerySpotPairLifecycleResponseSDKType, QuerySpotDelistCursorRequest, QuerySpotDelistCursorResponseSDKType, QueryOrderFillAmountRequest, QueryOrderFillAmountResponseSDKType, QueryNextClobPairIdRequest, QueryNextClobPairIdResponseSDKType, QueryLeverageRequest, QueryLeverageResponseSDKType } from "./query";
export class LCDQueryClient {
  req: LCDClient;

  constructor({
    requestClient
  }: {
    requestClient: LCDClient;
  }) {
    this.req = requestClient;
    this.clobPair = this.clobPair.bind(this);
    this.clobPairAll = this.clobPairAll.bind(this);
    this.equityTierLimitConfiguration = this.equityTierLimitConfiguration.bind(this);
    this.blockRateLimitConfiguration = this.blockRateLimitConfiguration.bind(this);
    this.liquidationsConfiguration = this.liquidationsConfiguration.bind(this);
    this.spotResourceParams = this.spotResourceParams.bind(this);
    this.statefulSpotReservation = this.statefulSpotReservation.bind(this);
    this.spotStatefulOrdersByClobPair = this.spotStatefulOrdersByClobPair.bind(this);
    this.spotPairLifecycle = this.spotPairLifecycle.bind(this);
    this.spotDelistCursor = this.spotDelistCursor.bind(this);
    this.orderFillAmount = this.orderFillAmount.bind(this);
    this.nextClobPairId = this.nextClobPairId.bind(this);
    this.leverage = this.leverage.bind(this);
  }
  /* Queries a ClobPair by id. */


  async clobPair(params: QueryGetClobPairRequest): Promise<QueryClobPairResponseSDKType> {
    const endpoint = `dydxprotocol/clob/clob_pair/${params.id}`;
    return await this.req.get<QueryClobPairResponseSDKType>(endpoint);
  }
  /* Queries a list of ClobPair items. */


  async clobPairAll(params: QueryAllClobPairRequest = {
    pagination: undefined
  }): Promise<QueryClobPairAllResponseSDKType> {
    const options: any = {
      params: {}
    };

    if (typeof params?.pagination !== "undefined") {
      setPaginationParams(options, params.pagination);
    }

    const endpoint = `dydxprotocol/clob/clob_pair`;
    return await this.req.get<QueryClobPairAllResponseSDKType>(endpoint, options);
  }
  /* Queries EquityTierLimitConfiguration. */


  async equityTierLimitConfiguration(_params: QueryEquityTierLimitConfigurationRequest = {}): Promise<QueryEquityTierLimitConfigurationResponseSDKType> {
    const endpoint = `dydxprotocol/clob/equity_tier`;
    return await this.req.get<QueryEquityTierLimitConfigurationResponseSDKType>(endpoint);
  }
  /* Queries BlockRateLimitConfiguration. */


  async blockRateLimitConfiguration(_params: QueryBlockRateLimitConfigurationRequest = {}): Promise<QueryBlockRateLimitConfigurationResponseSDKType> {
    const endpoint = `dydxprotocol/clob/block_rate`;
    return await this.req.get<QueryBlockRateLimitConfigurationResponseSDKType>(endpoint);
  }
  /* Queries LiquidationsConfiguration. */


  async liquidationsConfiguration(_params: QueryLiquidationsConfigurationRequest = {}): Promise<QueryLiquidationsConfigurationResponseSDKType> {
    const endpoint = `dydxprotocol/clob/liquidations_config`;
    return await this.req.get<QueryLiquidationsConfigurationResponseSDKType>(endpoint);
  }
  /* Queries the spot resource parameters. */


  async spotResourceParams(_params: QuerySpotResourceParamsRequest = {}): Promise<QuerySpotResourceParamsResponseSDKType> {
    const endpoint = `dydxprotocol/clob/spot_resource_params`;
    return await this.req.get<QuerySpotResourceParamsResponseSDKType>(endpoint);
  }
  /* Queries the reservation owned by one spot long-term order. */


  async statefulSpotReservation(params: QueryStatefulSpotReservationRequest): Promise<QueryStatefulSpotReservationResponseSDKType> {
    const options: any = {
      params: {}
    };

    if (typeof params?.orderId !== "undefined") {
      options.params.order_id = params.orderId;
    }

    const endpoint = `dydxprotocol/clob/spot_reservation`;
    return await this.req.get<QueryStatefulSpotReservationResponseSDKType>(endpoint, options);
  }
  /* Queries active spot long-term order ids for one CLOB pair. */


  async spotStatefulOrdersByClobPair(params: QuerySpotStatefulOrdersByClobPairRequest): Promise<QuerySpotStatefulOrdersByClobPairResponseSDKType> {
    const options: any = {
      params: {}
    };

    if (typeof params?.pagination !== "undefined") {
      setPaginationParams(options, params.pagination);
    }

    const endpoint = `dydxprotocol/clob/spot_stateful_orders/${params.clobPairId}`;
    return await this.req.get<QuerySpotStatefulOrdersByClobPairResponseSDKType>(endpoint, options);
  }
  /* Queries the pause source and final-settlement flag for one Spot pair. */


  async spotPairLifecycle(params: QuerySpotPairLifecycleRequest): Promise<QuerySpotPairLifecycleResponseSDKType> {
    const endpoint = `dydxprotocol/clob/spot_pair_lifecycle/${params.clobPairId}`;
    return await this.req.get<QuerySpotPairLifecycleResponseSDKType>(endpoint);
  }
  /* Queries the long-term delist cursor for one Spot pair. */


  async spotDelistCursor(params: QuerySpotDelistCursorRequest): Promise<QuerySpotDelistCursorResponseSDKType> {
    const endpoint = `dydxprotocol/clob/spot_delist_cursor/${params.clobPairId}`;
    return await this.req.get<QuerySpotDelistCursorResponseSDKType>(endpoint);
  }
  /* Queries the current filled base quantums for one order. */


  async orderFillAmount(params: QueryOrderFillAmountRequest): Promise<QueryOrderFillAmountResponseSDKType> {
    const endpoint = `dydxprotocol/clob/order_fill_amount/${params.owner}/${params.number}/${params.clientId}/${params.clobPairId}/${params.orderFlags}`;
    return await this.req.get<QueryOrderFillAmountResponseSDKType>(endpoint);
  }
  /* Queries the next clob pair id. */


  async nextClobPairId(_params: QueryNextClobPairIdRequest = {}): Promise<QueryNextClobPairIdResponseSDKType> {
    const endpoint = `dydxprotocol/clob/next_clob_pair_id`;
    return await this.req.get<QueryNextClobPairIdResponseSDKType>(endpoint);
  }
  /* Queries leverage for a subaccount. */


  async leverage(params: QueryLeverageRequest): Promise<QueryLeverageResponseSDKType> {
    const endpoint = `dydxprotocol/clob/leverage/${params.owner}/${params.number}`;
    return await this.req.get<QueryLeverageResponseSDKType>(endpoint);
  }

}