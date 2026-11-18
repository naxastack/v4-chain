import { Asset, AssetSDKType } from "./asset";
import { AssetPolicy, AssetPolicySDKType, AssetPolicyState, AssetPolicyStateSDKType, AssetLifecycleTask, AssetLifecycleTaskSDKType, AssetLifecycleSchedulerCursor, AssetLifecycleSchedulerCursorSDKType } from "./asset_policy";
import * as _m0 from "protobufjs/minimal";
import { DeepPartial } from "../../helpers";
/** GenesisState defines the assets module's genesis state. */

export interface GenesisState {
  assets: Asset[];
  assetPolicies: AssetPolicy[];
  assetPolicyStates: AssetPolicyState[];
  assetLifecycleTasks: AssetLifecycleTask[];
  assetLifecycleSchedulerCursor?: AssetLifecycleSchedulerCursor;
}
/** GenesisState defines the assets module's genesis state. */

export interface GenesisStateSDKType {
  assets: AssetSDKType[];
  asset_policies: AssetPolicySDKType[];
  asset_policy_states: AssetPolicyStateSDKType[];
  asset_lifecycle_tasks: AssetLifecycleTaskSDKType[];
  asset_lifecycle_scheduler_cursor?: AssetLifecycleSchedulerCursorSDKType;
}

function createBaseGenesisState(): GenesisState {
  return {
    assets: [],
    assetPolicies: [],
    assetPolicyStates: [],
    assetLifecycleTasks: [],
    assetLifecycleSchedulerCursor: undefined
  };
}

export const GenesisState = {
  encode(message: GenesisState, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    for (const v of message.assets) {
      Asset.encode(v!, writer.uint32(10).fork()).ldelim();
    }

    for (const v of message.assetPolicies) {
      AssetPolicy.encode(v!, writer.uint32(18).fork()).ldelim();
    }

    for (const v of message.assetPolicyStates) {
      AssetPolicyState.encode(v!, writer.uint32(26).fork()).ldelim();
    }

    for (const v of message.assetLifecycleTasks) {
      AssetLifecycleTask.encode(v!, writer.uint32(34).fork()).ldelim();
    }

    if (message.assetLifecycleSchedulerCursor !== undefined) {
      AssetLifecycleSchedulerCursor.encode(message.assetLifecycleSchedulerCursor, writer.uint32(42).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): GenesisState {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseGenesisState();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.assets.push(Asset.decode(reader, reader.uint32()));
          break;

        case 2:
          message.assetPolicies.push(AssetPolicy.decode(reader, reader.uint32()));
          break;

        case 3:
          message.assetPolicyStates.push(AssetPolicyState.decode(reader, reader.uint32()));
          break;

        case 4:
          message.assetLifecycleTasks.push(AssetLifecycleTask.decode(reader, reader.uint32()));
          break;

        case 5:
          message.assetLifecycleSchedulerCursor = AssetLifecycleSchedulerCursor.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<GenesisState>): GenesisState {
    const message = createBaseGenesisState();
    message.assets = object.assets?.map(e => Asset.fromPartial(e)) || [];
    message.assetPolicies = object.assetPolicies?.map(e => AssetPolicy.fromPartial(e)) || [];
    message.assetPolicyStates = object.assetPolicyStates?.map(e => AssetPolicyState.fromPartial(e)) || [];
    message.assetLifecycleTasks = object.assetLifecycleTasks?.map(e => AssetLifecycleTask.fromPartial(e)) || [];
    message.assetLifecycleSchedulerCursor = object.assetLifecycleSchedulerCursor !== undefined && object.assetLifecycleSchedulerCursor !== null ? AssetLifecycleSchedulerCursor.fromPartial(object.assetLifecycleSchedulerCursor) : undefined;
    return message;
  }

};