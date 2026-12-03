import { Rpc } from "../../helpers";
import * as _m0 from "protobufjs/minimal";
import { QueryClient, createProtobufRpcClient } from "@cosmjs/stargate";
import { QueryBusinessAccountsRequest, QueryBusinessAccountsResponse, QueryGetSubaccountRequest, QuerySubaccountResponse, QueryAllSubaccountRequest, QuerySubaccountAllResponse, QueryGetWithdrawalAndTransfersBlockedInfoRequest, QueryGetWithdrawalAndTransfersBlockedInfoResponse, QueryCollateralPoolAddressRequest, QueryCollateralPoolAddressResponse, QuerySpotOrderEpochRequest, QuerySpotOrderEpochResponse } from "./query";
/** Query defines the gRPC querier service. */

export interface Query {
  /** BusinessAccounts returns the two explicitly typed accounts of an owner. */
  businessAccounts(request: QueryBusinessAccountsRequest): Promise<QueryBusinessAccountsResponse>;
  /** Queries a Subaccount by id */

  subaccount(request: QueryGetSubaccountRequest): Promise<QuerySubaccountResponse>;
  /** Queries a list of Subaccount items. */

  subaccountAll(request?: QueryAllSubaccountRequest): Promise<QuerySubaccountAllResponse>;
  /**
   * Queries information about whether withdrawal and transfers are blocked, and
   * if so which block they are re-enabled on.
   */

  getWithdrawalAndTransfersBlockedInfo(request: QueryGetWithdrawalAndTransfersBlockedInfoRequest): Promise<QueryGetWithdrawalAndTransfersBlockedInfoResponse>;
  /** Queries the collateral pool account address for a perpetual id. */

  collateralPoolAddress(request: QueryCollateralPoolAddressRequest): Promise<QueryCollateralPoolAddressResponse>;
  /** Queries the current spot short-term order epoch for one asset. */

  spotOrderEpoch(request: QuerySpotOrderEpochRequest): Promise<QuerySpotOrderEpochResponse>;
}
export class QueryClientImpl implements Query {
  private readonly rpc: Rpc;

  constructor(rpc: Rpc) {
    this.rpc = rpc;
    this.businessAccounts = this.businessAccounts.bind(this);
    this.subaccount = this.subaccount.bind(this);
    this.subaccountAll = this.subaccountAll.bind(this);
    this.getWithdrawalAndTransfersBlockedInfo = this.getWithdrawalAndTransfersBlockedInfo.bind(this);
    this.collateralPoolAddress = this.collateralPoolAddress.bind(this);
    this.spotOrderEpoch = this.spotOrderEpoch.bind(this);
  }

  businessAccounts(request: QueryBusinessAccountsRequest): Promise<QueryBusinessAccountsResponse> {
    const data = QueryBusinessAccountsRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.subaccounts.Query", "BusinessAccounts", data);
    return promise.then(data => QueryBusinessAccountsResponse.decode(new _m0.Reader(data)));
  }

  subaccount(request: QueryGetSubaccountRequest): Promise<QuerySubaccountResponse> {
    const data = QueryGetSubaccountRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.subaccounts.Query", "Subaccount", data);
    return promise.then(data => QuerySubaccountResponse.decode(new _m0.Reader(data)));
  }

  subaccountAll(request: QueryAllSubaccountRequest = {
    pagination: undefined
  }): Promise<QuerySubaccountAllResponse> {
    const data = QueryAllSubaccountRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.subaccounts.Query", "SubaccountAll", data);
    return promise.then(data => QuerySubaccountAllResponse.decode(new _m0.Reader(data)));
  }

  getWithdrawalAndTransfersBlockedInfo(request: QueryGetWithdrawalAndTransfersBlockedInfoRequest): Promise<QueryGetWithdrawalAndTransfersBlockedInfoResponse> {
    const data = QueryGetWithdrawalAndTransfersBlockedInfoRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.subaccounts.Query", "GetWithdrawalAndTransfersBlockedInfo", data);
    return promise.then(data => QueryGetWithdrawalAndTransfersBlockedInfoResponse.decode(new _m0.Reader(data)));
  }

  collateralPoolAddress(request: QueryCollateralPoolAddressRequest): Promise<QueryCollateralPoolAddressResponse> {
    const data = QueryCollateralPoolAddressRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.subaccounts.Query", "CollateralPoolAddress", data);
    return promise.then(data => QueryCollateralPoolAddressResponse.decode(new _m0.Reader(data)));
  }

  spotOrderEpoch(request: QuerySpotOrderEpochRequest): Promise<QuerySpotOrderEpochResponse> {
    const data = QuerySpotOrderEpochRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.subaccounts.Query", "SpotOrderEpoch", data);
    return promise.then(data => QuerySpotOrderEpochResponse.decode(new _m0.Reader(data)));
  }

}
export const createRpcQueryExtension = (base: QueryClient) => {
  const rpc = createProtobufRpcClient(base);
  const queryService = new QueryClientImpl(rpc);
  return {
    businessAccounts(request: QueryBusinessAccountsRequest): Promise<QueryBusinessAccountsResponse> {
      return queryService.businessAccounts(request);
    },

    subaccount(request: QueryGetSubaccountRequest): Promise<QuerySubaccountResponse> {
      return queryService.subaccount(request);
    },

    subaccountAll(request?: QueryAllSubaccountRequest): Promise<QuerySubaccountAllResponse> {
      return queryService.subaccountAll(request);
    },

    getWithdrawalAndTransfersBlockedInfo(request: QueryGetWithdrawalAndTransfersBlockedInfoRequest): Promise<QueryGetWithdrawalAndTransfersBlockedInfoResponse> {
      return queryService.getWithdrawalAndTransfersBlockedInfo(request);
    },

    collateralPoolAddress(request: QueryCollateralPoolAddressRequest): Promise<QueryCollateralPoolAddressResponse> {
      return queryService.collateralPoolAddress(request);
    },

    spotOrderEpoch(request: QuerySpotOrderEpochRequest): Promise<QuerySpotOrderEpochResponse> {
      return queryService.spotOrderEpoch(request);
    }

  };
};