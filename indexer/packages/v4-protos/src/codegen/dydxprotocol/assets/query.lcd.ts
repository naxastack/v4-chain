import { setPaginationParams } from "../../helpers";
import { LCDClient } from "@osmonauts/lcd";
import { QueryAssetRequest, QueryAssetResponseSDKType, QueryAllAssetsRequest, QueryAllAssetsResponseSDKType, QueryAssetPolicyRequest, QueryAssetPolicyResponseSDKType, QueryAllAssetPoliciesRequest, QueryAllAssetPoliciesResponseSDKType, QueryAssetPolicyStateRequest, QueryAssetPolicyStateResponseSDKType, QueryAssetLifecycleTaskRequest, QueryAssetLifecycleTaskResponseSDKType, QueryAssetLifecycleSchedulerCursorRequest, QueryAssetLifecycleSchedulerCursorResponseSDKType } from "./query";
export class LCDQueryClient {
  req: LCDClient;

  constructor({
    requestClient
  }: {
    requestClient: LCDClient;
  }) {
    this.req = requestClient;
    this.asset = this.asset.bind(this);
    this.allAssets = this.allAssets.bind(this);
    this.assetPolicy = this.assetPolicy.bind(this);
    this.allAssetPolicies = this.allAssetPolicies.bind(this);
    this.assetPolicyState = this.assetPolicyState.bind(this);
    this.assetLifecycleTask = this.assetLifecycleTask.bind(this);
    this.assetLifecycleSchedulerCursor = this.assetLifecycleSchedulerCursor.bind(this);
  }
  /* Queries a Asset by id. */


  async asset(params: QueryAssetRequest): Promise<QueryAssetResponseSDKType> {
    const endpoint = `dydxprotocol/assets/asset/${params.id}`;
    return await this.req.get<QueryAssetResponseSDKType>(endpoint);
  }
  /* Queries a list of Asset items. */


  async allAssets(params: QueryAllAssetsRequest = {
    pagination: undefined
  }): Promise<QueryAllAssetsResponseSDKType> {
    const options: any = {
      params: {}
    };

    if (typeof params?.pagination !== "undefined") {
      setPaginationParams(options, params.pagination);
    }

    const endpoint = `dydxprotocol/assets/asset`;
    return await this.req.get<QueryAllAssetsResponseSDKType>(endpoint, options);
  }
  /* Queries an AssetPolicy by asset id. */


  async assetPolicy(params: QueryAssetPolicyRequest): Promise<QueryAssetPolicyResponseSDKType> {
    const endpoint = `dydxprotocol/assets/asset_policy/${params.assetId}`;
    return await this.req.get<QueryAssetPolicyResponseSDKType>(endpoint);
  }
  /* Queries all AssetPolicy items. */


  async allAssetPolicies(params: QueryAllAssetPoliciesRequest = {
    pagination: undefined
  }): Promise<QueryAllAssetPoliciesResponseSDKType> {
    const options: any = {
      params: {}
    };

    if (typeof params?.pagination !== "undefined") {
      setPaginationParams(options, params.pagination);
    }

    const endpoint = `dydxprotocol/assets/asset_policy`;
    return await this.req.get<QueryAllAssetPoliciesResponseSDKType>(endpoint, options);
  }
  /* Queries the policy version state for one asset. */


  async assetPolicyState(params: QueryAssetPolicyStateRequest): Promise<QueryAssetPolicyStateResponseSDKType> {
    const endpoint = `dydxprotocol/assets/asset_policy_state/${params.assetId}`;
    return await this.req.get<QueryAssetPolicyStateResponseSDKType>(endpoint);
  }
  /* Queries the lifecycle task for one asset. */


  async assetLifecycleTask(params: QueryAssetLifecycleTaskRequest): Promise<QueryAssetLifecycleTaskResponseSDKType> {
    const endpoint = `dydxprotocol/assets/asset_lifecycle_task/${params.assetId}`;
    return await this.req.get<QueryAssetLifecycleTaskResponseSDKType>(endpoint);
  }
  /* Queries the asset lifecycle scheduler cursor. */


  async assetLifecycleSchedulerCursor(_params: QueryAssetLifecycleSchedulerCursorRequest = {}): Promise<QueryAssetLifecycleSchedulerCursorResponseSDKType> {
    const endpoint = `dydxprotocol/assets/asset_lifecycle_scheduler_cursor`;
    return await this.req.get<QueryAssetLifecycleSchedulerCursorResponseSDKType>(endpoint);
  }

}