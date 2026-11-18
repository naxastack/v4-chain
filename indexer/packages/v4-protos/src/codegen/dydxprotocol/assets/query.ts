import { PageRequest, PageRequestSDKType, PageResponse, PageResponseSDKType } from "../../cosmos/base/query/v1beta1/pagination";
import { Asset, AssetSDKType } from "./asset";
import { AssetPolicy, AssetPolicySDKType, AssetPolicyState, AssetPolicyStateSDKType, AssetLifecycleTask, AssetLifecycleTaskSDKType, AssetLifecycleSchedulerCursor, AssetLifecycleSchedulerCursorSDKType } from "./asset_policy";
import * as _m0 from "protobufjs/minimal";
import { DeepPartial } from "../../helpers";
/** Queries an Asset by id. */

export interface QueryAssetRequest {
  /** Queries an Asset by id. */
  id: number;
}
/** Queries an Asset by id. */

export interface QueryAssetRequestSDKType {
  /** Queries an Asset by id. */
  id: number;
}
/** QueryAssetResponse is response type for the Asset RPC method. */

export interface QueryAssetResponse {
  /** QueryAssetResponse is response type for the Asset RPC method. */
  asset?: Asset;
}
/** QueryAssetResponse is response type for the Asset RPC method. */

export interface QueryAssetResponseSDKType {
  /** QueryAssetResponse is response type for the Asset RPC method. */
  asset?: AssetSDKType;
}
/** Queries a list of Asset items. */

export interface QueryAllAssetsRequest {
  pagination?: PageRequest;
}
/** Queries a list of Asset items. */

export interface QueryAllAssetsRequestSDKType {
  pagination?: PageRequestSDKType;
}
/** QueryAllAssetsResponse is response type for the AllAssets RPC method. */

export interface QueryAllAssetsResponse {
  asset: Asset[];
  pagination?: PageResponse;
}
/** QueryAllAssetsResponse is response type for the AllAssets RPC method. */

export interface QueryAllAssetsResponseSDKType {
  asset: AssetSDKType[];
  pagination?: PageResponseSDKType;
}
/** QueryAssetPolicyRequest queries an AssetPolicy by asset id. */

export interface QueryAssetPolicyRequest {
  /** QueryAssetPolicyRequest queries an AssetPolicy by asset id. */
  assetId: number;
}
/** QueryAssetPolicyRequest queries an AssetPolicy by asset id. */

export interface QueryAssetPolicyRequestSDKType {
  /** QueryAssetPolicyRequest queries an AssetPolicy by asset id. */
  asset_id: number;
}
/** QueryAssetPolicyResponse is the response for the AssetPolicy RPC. */

export interface QueryAssetPolicyResponse {
  policy?: AssetPolicy;
}
/** QueryAssetPolicyResponse is the response for the AssetPolicy RPC. */

export interface QueryAssetPolicyResponseSDKType {
  policy?: AssetPolicySDKType;
}
/** QueryAllAssetPoliciesRequest queries all asset policies. */

export interface QueryAllAssetPoliciesRequest {
  pagination?: PageRequest;
}
/** QueryAllAssetPoliciesRequest queries all asset policies. */

export interface QueryAllAssetPoliciesRequestSDKType {
  pagination?: PageRequestSDKType;
}
/** QueryAllAssetPoliciesResponse contains all requested asset policies. */

export interface QueryAllAssetPoliciesResponse {
  policies: AssetPolicy[];
  pagination?: PageResponse;
}
/** QueryAllAssetPoliciesResponse contains all requested asset policies. */

export interface QueryAllAssetPoliciesResponseSDKType {
  policies: AssetPolicySDKType[];
  pagination?: PageResponseSDKType;
}
/** QueryAssetPolicyStateRequest queries policy versions by asset id. */

export interface QueryAssetPolicyStateRequest {
  /** QueryAssetPolicyStateRequest queries policy versions by asset id. */
  assetId: number;
}
/** QueryAssetPolicyStateRequest queries policy versions by asset id. */

export interface QueryAssetPolicyStateRequestSDKType {
  /** QueryAssetPolicyStateRequest queries policy versions by asset id. */
  asset_id: number;
}
/** QueryAssetPolicyStateResponse contains one asset policy version record. */

export interface QueryAssetPolicyStateResponse {
  state?: AssetPolicyState;
}
/** QueryAssetPolicyStateResponse contains one asset policy version record. */

export interface QueryAssetPolicyStateResponseSDKType {
  state?: AssetPolicyStateSDKType;
}
/** QueryAssetLifecycleTaskRequest queries one lifecycle task by asset id. */

export interface QueryAssetLifecycleTaskRequest {
  /** QueryAssetLifecycleTaskRequest queries one lifecycle task by asset id. */
  assetId: number;
}
/** QueryAssetLifecycleTaskRequest queries one lifecycle task by asset id. */

export interface QueryAssetLifecycleTaskRequestSDKType {
  /** QueryAssetLifecycleTaskRequest queries one lifecycle task by asset id. */
  asset_id: number;
}
/** QueryAssetLifecycleTaskResponse contains one lifecycle task. */

export interface QueryAssetLifecycleTaskResponse {
  task?: AssetLifecycleTask;
}
/** QueryAssetLifecycleTaskResponse contains one lifecycle task. */

export interface QueryAssetLifecycleTaskResponseSDKType {
  task?: AssetLifecycleTaskSDKType;
}
/** QueryAssetLifecycleSchedulerCursorRequest queries the scheduler cursor. */

export interface QueryAssetLifecycleSchedulerCursorRequest {}
/** QueryAssetLifecycleSchedulerCursorRequest queries the scheduler cursor. */

export interface QueryAssetLifecycleSchedulerCursorRequestSDKType {}
/** QueryAssetLifecycleSchedulerCursorResponse contains the scheduler cursor. */

export interface QueryAssetLifecycleSchedulerCursorResponse {
  cursor?: AssetLifecycleSchedulerCursor;
}
/** QueryAssetLifecycleSchedulerCursorResponse contains the scheduler cursor. */

export interface QueryAssetLifecycleSchedulerCursorResponseSDKType {
  cursor?: AssetLifecycleSchedulerCursorSDKType;
}

function createBaseQueryAssetRequest(): QueryAssetRequest {
  return {
    id: 0
  };
}

export const QueryAssetRequest = {
  encode(message: QueryAssetRequest, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.id !== 0) {
      writer.uint32(8).uint32(message.id);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryAssetRequest {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryAssetRequest();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.id = reader.uint32();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryAssetRequest>): QueryAssetRequest {
    const message = createBaseQueryAssetRequest();
    message.id = object.id ?? 0;
    return message;
  }

};

function createBaseQueryAssetResponse(): QueryAssetResponse {
  return {
    asset: undefined
  };
}

export const QueryAssetResponse = {
  encode(message: QueryAssetResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.asset !== undefined) {
      Asset.encode(message.asset, writer.uint32(10).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryAssetResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryAssetResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.asset = Asset.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryAssetResponse>): QueryAssetResponse {
    const message = createBaseQueryAssetResponse();
    message.asset = object.asset !== undefined && object.asset !== null ? Asset.fromPartial(object.asset) : undefined;
    return message;
  }

};

function createBaseQueryAllAssetsRequest(): QueryAllAssetsRequest {
  return {
    pagination: undefined
  };
}

export const QueryAllAssetsRequest = {
  encode(message: QueryAllAssetsRequest, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.pagination !== undefined) {
      PageRequest.encode(message.pagination, writer.uint32(10).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryAllAssetsRequest {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryAllAssetsRequest();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.pagination = PageRequest.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryAllAssetsRequest>): QueryAllAssetsRequest {
    const message = createBaseQueryAllAssetsRequest();
    message.pagination = object.pagination !== undefined && object.pagination !== null ? PageRequest.fromPartial(object.pagination) : undefined;
    return message;
  }

};

function createBaseQueryAllAssetsResponse(): QueryAllAssetsResponse {
  return {
    asset: [],
    pagination: undefined
  };
}

export const QueryAllAssetsResponse = {
  encode(message: QueryAllAssetsResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    for (const v of message.asset) {
      Asset.encode(v!, writer.uint32(10).fork()).ldelim();
    }

    if (message.pagination !== undefined) {
      PageResponse.encode(message.pagination, writer.uint32(18).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryAllAssetsResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryAllAssetsResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.asset.push(Asset.decode(reader, reader.uint32()));
          break;

        case 2:
          message.pagination = PageResponse.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryAllAssetsResponse>): QueryAllAssetsResponse {
    const message = createBaseQueryAllAssetsResponse();
    message.asset = object.asset?.map(e => Asset.fromPartial(e)) || [];
    message.pagination = object.pagination !== undefined && object.pagination !== null ? PageResponse.fromPartial(object.pagination) : undefined;
    return message;
  }

};

function createBaseQueryAssetPolicyRequest(): QueryAssetPolicyRequest {
  return {
    assetId: 0
  };
}

export const QueryAssetPolicyRequest = {
  encode(message: QueryAssetPolicyRequest, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.assetId !== 0) {
      writer.uint32(8).uint32(message.assetId);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryAssetPolicyRequest {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryAssetPolicyRequest();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.assetId = reader.uint32();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryAssetPolicyRequest>): QueryAssetPolicyRequest {
    const message = createBaseQueryAssetPolicyRequest();
    message.assetId = object.assetId ?? 0;
    return message;
  }

};

function createBaseQueryAssetPolicyResponse(): QueryAssetPolicyResponse {
  return {
    policy: undefined
  };
}

export const QueryAssetPolicyResponse = {
  encode(message: QueryAssetPolicyResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.policy !== undefined) {
      AssetPolicy.encode(message.policy, writer.uint32(10).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryAssetPolicyResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryAssetPolicyResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.policy = AssetPolicy.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryAssetPolicyResponse>): QueryAssetPolicyResponse {
    const message = createBaseQueryAssetPolicyResponse();
    message.policy = object.policy !== undefined && object.policy !== null ? AssetPolicy.fromPartial(object.policy) : undefined;
    return message;
  }

};

function createBaseQueryAllAssetPoliciesRequest(): QueryAllAssetPoliciesRequest {
  return {
    pagination: undefined
  };
}

export const QueryAllAssetPoliciesRequest = {
  encode(message: QueryAllAssetPoliciesRequest, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.pagination !== undefined) {
      PageRequest.encode(message.pagination, writer.uint32(10).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryAllAssetPoliciesRequest {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryAllAssetPoliciesRequest();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.pagination = PageRequest.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryAllAssetPoliciesRequest>): QueryAllAssetPoliciesRequest {
    const message = createBaseQueryAllAssetPoliciesRequest();
    message.pagination = object.pagination !== undefined && object.pagination !== null ? PageRequest.fromPartial(object.pagination) : undefined;
    return message;
  }

};

function createBaseQueryAllAssetPoliciesResponse(): QueryAllAssetPoliciesResponse {
  return {
    policies: [],
    pagination: undefined
  };
}

export const QueryAllAssetPoliciesResponse = {
  encode(message: QueryAllAssetPoliciesResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    for (const v of message.policies) {
      AssetPolicy.encode(v!, writer.uint32(10).fork()).ldelim();
    }

    if (message.pagination !== undefined) {
      PageResponse.encode(message.pagination, writer.uint32(18).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryAllAssetPoliciesResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryAllAssetPoliciesResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.policies.push(AssetPolicy.decode(reader, reader.uint32()));
          break;

        case 2:
          message.pagination = PageResponse.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryAllAssetPoliciesResponse>): QueryAllAssetPoliciesResponse {
    const message = createBaseQueryAllAssetPoliciesResponse();
    message.policies = object.policies?.map(e => AssetPolicy.fromPartial(e)) || [];
    message.pagination = object.pagination !== undefined && object.pagination !== null ? PageResponse.fromPartial(object.pagination) : undefined;
    return message;
  }

};

function createBaseQueryAssetPolicyStateRequest(): QueryAssetPolicyStateRequest {
  return {
    assetId: 0
  };
}

export const QueryAssetPolicyStateRequest = {
  encode(message: QueryAssetPolicyStateRequest, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.assetId !== 0) {
      writer.uint32(8).uint32(message.assetId);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryAssetPolicyStateRequest {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryAssetPolicyStateRequest();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.assetId = reader.uint32();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryAssetPolicyStateRequest>): QueryAssetPolicyStateRequest {
    const message = createBaseQueryAssetPolicyStateRequest();
    message.assetId = object.assetId ?? 0;
    return message;
  }

};

function createBaseQueryAssetPolicyStateResponse(): QueryAssetPolicyStateResponse {
  return {
    state: undefined
  };
}

export const QueryAssetPolicyStateResponse = {
  encode(message: QueryAssetPolicyStateResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.state !== undefined) {
      AssetPolicyState.encode(message.state, writer.uint32(10).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryAssetPolicyStateResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryAssetPolicyStateResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.state = AssetPolicyState.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryAssetPolicyStateResponse>): QueryAssetPolicyStateResponse {
    const message = createBaseQueryAssetPolicyStateResponse();
    message.state = object.state !== undefined && object.state !== null ? AssetPolicyState.fromPartial(object.state) : undefined;
    return message;
  }

};

function createBaseQueryAssetLifecycleTaskRequest(): QueryAssetLifecycleTaskRequest {
  return {
    assetId: 0
  };
}

export const QueryAssetLifecycleTaskRequest = {
  encode(message: QueryAssetLifecycleTaskRequest, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.assetId !== 0) {
      writer.uint32(8).uint32(message.assetId);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryAssetLifecycleTaskRequest {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryAssetLifecycleTaskRequest();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.assetId = reader.uint32();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryAssetLifecycleTaskRequest>): QueryAssetLifecycleTaskRequest {
    const message = createBaseQueryAssetLifecycleTaskRequest();
    message.assetId = object.assetId ?? 0;
    return message;
  }

};

function createBaseQueryAssetLifecycleTaskResponse(): QueryAssetLifecycleTaskResponse {
  return {
    task: undefined
  };
}

export const QueryAssetLifecycleTaskResponse = {
  encode(message: QueryAssetLifecycleTaskResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.task !== undefined) {
      AssetLifecycleTask.encode(message.task, writer.uint32(10).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryAssetLifecycleTaskResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryAssetLifecycleTaskResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.task = AssetLifecycleTask.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryAssetLifecycleTaskResponse>): QueryAssetLifecycleTaskResponse {
    const message = createBaseQueryAssetLifecycleTaskResponse();
    message.task = object.task !== undefined && object.task !== null ? AssetLifecycleTask.fromPartial(object.task) : undefined;
    return message;
  }

};

function createBaseQueryAssetLifecycleSchedulerCursorRequest(): QueryAssetLifecycleSchedulerCursorRequest {
  return {};
}

export const QueryAssetLifecycleSchedulerCursorRequest = {
  encode(_: QueryAssetLifecycleSchedulerCursorRequest, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryAssetLifecycleSchedulerCursorRequest {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryAssetLifecycleSchedulerCursorRequest();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(_: DeepPartial<QueryAssetLifecycleSchedulerCursorRequest>): QueryAssetLifecycleSchedulerCursorRequest {
    const message = createBaseQueryAssetLifecycleSchedulerCursorRequest();
    return message;
  }

};

function createBaseQueryAssetLifecycleSchedulerCursorResponse(): QueryAssetLifecycleSchedulerCursorResponse {
  return {
    cursor: undefined
  };
}

export const QueryAssetLifecycleSchedulerCursorResponse = {
  encode(message: QueryAssetLifecycleSchedulerCursorResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.cursor !== undefined) {
      AssetLifecycleSchedulerCursor.encode(message.cursor, writer.uint32(10).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryAssetLifecycleSchedulerCursorResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryAssetLifecycleSchedulerCursorResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.cursor = AssetLifecycleSchedulerCursor.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryAssetLifecycleSchedulerCursorResponse>): QueryAssetLifecycleSchedulerCursorResponse {
    const message = createBaseQueryAssetLifecycleSchedulerCursorResponse();
    message.cursor = object.cursor !== undefined && object.cursor !== null ? AssetLifecycleSchedulerCursor.fromPartial(object.cursor) : undefined;
    return message;
  }

};