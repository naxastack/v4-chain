import { Rpc } from "../../helpers";
import * as _m0 from "protobufjs/minimal";
import { QueryClient, createProtobufRpcClient } from "@cosmjs/stargate";
import { QueryAssetRequest, QueryAssetResponse, QueryAllAssetsRequest, QueryAllAssetsResponse, QueryAssetPolicyRequest, QueryAssetPolicyResponse, QueryAllAssetPoliciesRequest, QueryAllAssetPoliciesResponse, QueryAssetPolicyStateRequest, QueryAssetPolicyStateResponse, QueryAssetLifecycleTaskRequest, QueryAssetLifecycleTaskResponse, QueryAssetLifecycleSchedulerCursorRequest, QueryAssetLifecycleSchedulerCursorResponse } from "./query";
/** Query defines the gRPC querier service. */

export interface Query {
  /** Queries a Asset by id. */
  asset(request: QueryAssetRequest): Promise<QueryAssetResponse>;
  /** Queries a list of Asset items. */

  allAssets(request?: QueryAllAssetsRequest): Promise<QueryAllAssetsResponse>;
  /** Queries an AssetPolicy by asset id. */

  assetPolicy(request: QueryAssetPolicyRequest): Promise<QueryAssetPolicyResponse>;
  /** Queries all AssetPolicy items. */

  allAssetPolicies(request?: QueryAllAssetPoliciesRequest): Promise<QueryAllAssetPoliciesResponse>;
  /** Queries the policy version state for one asset. */

  assetPolicyState(request: QueryAssetPolicyStateRequest): Promise<QueryAssetPolicyStateResponse>;
  /** Queries the lifecycle task for one asset. */

  assetLifecycleTask(request: QueryAssetLifecycleTaskRequest): Promise<QueryAssetLifecycleTaskResponse>;
  /** Queries the asset lifecycle scheduler cursor. */

  assetLifecycleSchedulerCursor(request?: QueryAssetLifecycleSchedulerCursorRequest): Promise<QueryAssetLifecycleSchedulerCursorResponse>;
}
export class QueryClientImpl implements Query {
  private readonly rpc: Rpc;

  constructor(rpc: Rpc) {
    this.rpc = rpc;
    this.asset = this.asset.bind(this);
    this.allAssets = this.allAssets.bind(this);
    this.assetPolicy = this.assetPolicy.bind(this);
    this.allAssetPolicies = this.allAssetPolicies.bind(this);
    this.assetPolicyState = this.assetPolicyState.bind(this);
    this.assetLifecycleTask = this.assetLifecycleTask.bind(this);
    this.assetLifecycleSchedulerCursor = this.assetLifecycleSchedulerCursor.bind(this);
  }

  asset(request: QueryAssetRequest): Promise<QueryAssetResponse> {
    const data = QueryAssetRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.assets.Query", "Asset", data);
    return promise.then(data => QueryAssetResponse.decode(new _m0.Reader(data)));
  }

  allAssets(request: QueryAllAssetsRequest = {
    pagination: undefined
  }): Promise<QueryAllAssetsResponse> {
    const data = QueryAllAssetsRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.assets.Query", "AllAssets", data);
    return promise.then(data => QueryAllAssetsResponse.decode(new _m0.Reader(data)));
  }

  assetPolicy(request: QueryAssetPolicyRequest): Promise<QueryAssetPolicyResponse> {
    const data = QueryAssetPolicyRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.assets.Query", "AssetPolicy", data);
    return promise.then(data => QueryAssetPolicyResponse.decode(new _m0.Reader(data)));
  }

  allAssetPolicies(request: QueryAllAssetPoliciesRequest = {
    pagination: undefined
  }): Promise<QueryAllAssetPoliciesResponse> {
    const data = QueryAllAssetPoliciesRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.assets.Query", "AllAssetPolicies", data);
    return promise.then(data => QueryAllAssetPoliciesResponse.decode(new _m0.Reader(data)));
  }

  assetPolicyState(request: QueryAssetPolicyStateRequest): Promise<QueryAssetPolicyStateResponse> {
    const data = QueryAssetPolicyStateRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.assets.Query", "AssetPolicyState", data);
    return promise.then(data => QueryAssetPolicyStateResponse.decode(new _m0.Reader(data)));
  }

  assetLifecycleTask(request: QueryAssetLifecycleTaskRequest): Promise<QueryAssetLifecycleTaskResponse> {
    const data = QueryAssetLifecycleTaskRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.assets.Query", "AssetLifecycleTask", data);
    return promise.then(data => QueryAssetLifecycleTaskResponse.decode(new _m0.Reader(data)));
  }

  assetLifecycleSchedulerCursor(request: QueryAssetLifecycleSchedulerCursorRequest = {}): Promise<QueryAssetLifecycleSchedulerCursorResponse> {
    const data = QueryAssetLifecycleSchedulerCursorRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.assets.Query", "AssetLifecycleSchedulerCursor", data);
    return promise.then(data => QueryAssetLifecycleSchedulerCursorResponse.decode(new _m0.Reader(data)));
  }

}
export const createRpcQueryExtension = (base: QueryClient) => {
  const rpc = createProtobufRpcClient(base);
  const queryService = new QueryClientImpl(rpc);
  return {
    asset(request: QueryAssetRequest): Promise<QueryAssetResponse> {
      return queryService.asset(request);
    },

    allAssets(request?: QueryAllAssetsRequest): Promise<QueryAllAssetsResponse> {
      return queryService.allAssets(request);
    },

    assetPolicy(request: QueryAssetPolicyRequest): Promise<QueryAssetPolicyResponse> {
      return queryService.assetPolicy(request);
    },

    allAssetPolicies(request?: QueryAllAssetPoliciesRequest): Promise<QueryAllAssetPoliciesResponse> {
      return queryService.allAssetPolicies(request);
    },

    assetPolicyState(request: QueryAssetPolicyStateRequest): Promise<QueryAssetPolicyStateResponse> {
      return queryService.assetPolicyState(request);
    },

    assetLifecycleTask(request: QueryAssetLifecycleTaskRequest): Promise<QueryAssetLifecycleTaskResponse> {
      return queryService.assetLifecycleTask(request);
    },

    assetLifecycleSchedulerCursor(request?: QueryAssetLifecycleSchedulerCursorRequest): Promise<QueryAssetLifecycleSchedulerCursorResponse> {
      return queryService.assetLifecycleSchedulerCursor(request);
    }

  };
};