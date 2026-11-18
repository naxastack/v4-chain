import { Asset, AssetSDKType } from "./asset";
import { AssetPolicy, AssetPolicySDKType } from "./asset_policy";
import * as _m0 from "protobufjs/minimal";
import { DeepPartial } from "../../helpers";
/** MsgCreateAsset registers an asset and its initial policy. */

export interface MsgCreateAsset {
  authority: string;
  asset?: Asset;
  policy?: AssetPolicy;
}
/** MsgCreateAsset registers an asset and its initial policy. */

export interface MsgCreateAssetSDKType {
  authority: string;
  asset?: AssetSDKType;
  policy?: AssetPolicySDKType;
}
/** MsgCreateAssetResponse defines the CreateAsset response. */

export interface MsgCreateAssetResponse {}
/** MsgCreateAssetResponse defines the CreateAsset response. */

export interface MsgCreateAssetResponseSDKType {}
/** MsgUpdateAssetPolicy updates the mutable policy for an existing asset. */

export interface MsgUpdateAssetPolicy {
  authority: string;
  policy?: AssetPolicy;
}
/** MsgUpdateAssetPolicy updates the mutable policy for an existing asset. */

export interface MsgUpdateAssetPolicySDKType {
  authority: string;
  policy?: AssetPolicySDKType;
}
/** MsgUpdateAssetPolicyResponse defines the UpdateAssetPolicy response. */

export interface MsgUpdateAssetPolicyResponse {}
/** MsgUpdateAssetPolicyResponse defines the UpdateAssetPolicy response. */

export interface MsgUpdateAssetPolicyResponseSDKType {}

function createBaseMsgCreateAsset(): MsgCreateAsset {
  return {
    authority: "",
    asset: undefined,
    policy: undefined
  };
}

export const MsgCreateAsset = {
  encode(message: MsgCreateAsset, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.authority !== "") {
      writer.uint32(10).string(message.authority);
    }

    if (message.asset !== undefined) {
      Asset.encode(message.asset, writer.uint32(18).fork()).ldelim();
    }

    if (message.policy !== undefined) {
      AssetPolicy.encode(message.policy, writer.uint32(26).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgCreateAsset {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgCreateAsset();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.authority = reader.string();
          break;

        case 2:
          message.asset = Asset.decode(reader, reader.uint32());
          break;

        case 3:
          message.policy = AssetPolicy.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgCreateAsset>): MsgCreateAsset {
    const message = createBaseMsgCreateAsset();
    message.authority = object.authority ?? "";
    message.asset = object.asset !== undefined && object.asset !== null ? Asset.fromPartial(object.asset) : undefined;
    message.policy = object.policy !== undefined && object.policy !== null ? AssetPolicy.fromPartial(object.policy) : undefined;
    return message;
  }

};

function createBaseMsgCreateAssetResponse(): MsgCreateAssetResponse {
  return {};
}

export const MsgCreateAssetResponse = {
  encode(_: MsgCreateAssetResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgCreateAssetResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgCreateAssetResponse();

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

  fromPartial(_: DeepPartial<MsgCreateAssetResponse>): MsgCreateAssetResponse {
    const message = createBaseMsgCreateAssetResponse();
    return message;
  }

};

function createBaseMsgUpdateAssetPolicy(): MsgUpdateAssetPolicy {
  return {
    authority: "",
    policy: undefined
  };
}

export const MsgUpdateAssetPolicy = {
  encode(message: MsgUpdateAssetPolicy, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.authority !== "") {
      writer.uint32(10).string(message.authority);
    }

    if (message.policy !== undefined) {
      AssetPolicy.encode(message.policy, writer.uint32(18).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgUpdateAssetPolicy {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgUpdateAssetPolicy();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.authority = reader.string();
          break;

        case 2:
          message.policy = AssetPolicy.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgUpdateAssetPolicy>): MsgUpdateAssetPolicy {
    const message = createBaseMsgUpdateAssetPolicy();
    message.authority = object.authority ?? "";
    message.policy = object.policy !== undefined && object.policy !== null ? AssetPolicy.fromPartial(object.policy) : undefined;
    return message;
  }

};

function createBaseMsgUpdateAssetPolicyResponse(): MsgUpdateAssetPolicyResponse {
  return {};
}

export const MsgUpdateAssetPolicyResponse = {
  encode(_: MsgUpdateAssetPolicyResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgUpdateAssetPolicyResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgUpdateAssetPolicyResponse();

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

  fromPartial(_: DeepPartial<MsgUpdateAssetPolicyResponse>): MsgUpdateAssetPolicyResponse {
    const message = createBaseMsgUpdateAssetPolicyResponse();
    return message;
  }

};