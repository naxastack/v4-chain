import * as _m0 from "protobufjs/minimal";
import { DeepPartial, Long } from "../../helpers";
/** AssetPolicyStatus defines the lifecycle state of an asset policy. */

export enum AssetPolicyStatus {
  /** ASSET_POLICY_STATUS_UNSPECIFIED - Unspecified is not a valid persisted policy state. */
  ASSET_POLICY_STATUS_UNSPECIFIED = 0,

  /** ASSET_POLICY_STATUS_ACTIVE - Active permits operations enabled by the policy flags. */
  ASSET_POLICY_STATUS_ACTIVE = 1,

  /** ASSET_POLICY_STATUS_PAUSED - Paused blocks new deposits and trading while preserving withdrawals. */
  ASSET_POLICY_STATUS_PAUSED = 2,

  /**
   * ASSET_POLICY_STATUS_RETIRED - Retired permanently blocks new deposits and trading while preserving
   * withdrawals.
   */
  ASSET_POLICY_STATUS_RETIRED = 3,
  UNRECOGNIZED = -1,
}
/** AssetPolicyStatus defines the lifecycle state of an asset policy. */

export enum AssetPolicyStatusSDKType {
  /** ASSET_POLICY_STATUS_UNSPECIFIED - Unspecified is not a valid persisted policy state. */
  ASSET_POLICY_STATUS_UNSPECIFIED = 0,

  /** ASSET_POLICY_STATUS_ACTIVE - Active permits operations enabled by the policy flags. */
  ASSET_POLICY_STATUS_ACTIVE = 1,

  /** ASSET_POLICY_STATUS_PAUSED - Paused blocks new deposits and trading while preserving withdrawals. */
  ASSET_POLICY_STATUS_PAUSED = 2,

  /**
   * ASSET_POLICY_STATUS_RETIRED - Retired permanently blocks new deposits and trading while preserving
   * withdrawals.
   */
  ASSET_POLICY_STATUS_RETIRED = 3,
  UNRECOGNIZED = -1,
}
export function assetPolicyStatusFromJSON(object: any): AssetPolicyStatus {
  switch (object) {
    case 0:
    case "ASSET_POLICY_STATUS_UNSPECIFIED":
      return AssetPolicyStatus.ASSET_POLICY_STATUS_UNSPECIFIED;

    case 1:
    case "ASSET_POLICY_STATUS_ACTIVE":
      return AssetPolicyStatus.ASSET_POLICY_STATUS_ACTIVE;

    case 2:
    case "ASSET_POLICY_STATUS_PAUSED":
      return AssetPolicyStatus.ASSET_POLICY_STATUS_PAUSED;

    case 3:
    case "ASSET_POLICY_STATUS_RETIRED":
      return AssetPolicyStatus.ASSET_POLICY_STATUS_RETIRED;

    case -1:
    case "UNRECOGNIZED":
    default:
      return AssetPolicyStatus.UNRECOGNIZED;
  }
}
export function assetPolicyStatusToJSON(object: AssetPolicyStatus): string {
  switch (object) {
    case AssetPolicyStatus.ASSET_POLICY_STATUS_UNSPECIFIED:
      return "ASSET_POLICY_STATUS_UNSPECIFIED";

    case AssetPolicyStatus.ASSET_POLICY_STATUS_ACTIVE:
      return "ASSET_POLICY_STATUS_ACTIVE";

    case AssetPolicyStatus.ASSET_POLICY_STATUS_PAUSED:
      return "ASSET_POLICY_STATUS_PAUSED";

    case AssetPolicyStatus.ASSET_POLICY_STATUS_RETIRED:
      return "ASSET_POLICY_STATUS_RETIRED";

    case AssetPolicyStatus.UNRECOGNIZED:
    default:
      return "UNRECOGNIZED";
  }
}
/** AssetPolicy defines the mutable business permissions for an asset. */

export interface AssetPolicy {
  /** AssetId identifies the immutable Asset governed by this policy. */
  assetId: number;
  /** Status is the lifecycle state of the policy. */

  status: AssetPolicyStatus;
  /** DepositsEnabled permits new bank-to-funding deposits while active. */

  depositsEnabled: boolean;
  /** WithdrawalsEnabled permits funding-to-bank withdrawals. */

  withdrawalsEnabled: boolean;
  /** SpotTradingEnabled permits spot transfers, orders, and fills while active. */

  spotTradingEnabled: boolean;
  /** PerpetualEnabled permits use by existing perpetual asset paths. */

  perpetualEnabled: boolean;
}
/** AssetPolicy defines the mutable business permissions for an asset. */

export interface AssetPolicySDKType {
  /** AssetId identifies the immutable Asset governed by this policy. */
  asset_id: number;
  /** Status is the lifecycle state of the policy. */

  status: AssetPolicyStatusSDKType;
  /** DepositsEnabled permits new bank-to-funding deposits while active. */

  deposits_enabled: boolean;
  /** WithdrawalsEnabled permits funding-to-bank withdrawals. */

  withdrawals_enabled: boolean;
  /** SpotTradingEnabled permits spot transfers, orders, and fills while active. */

  spot_trading_enabled: boolean;
  /** PerpetualEnabled permits use by existing perpetual asset paths. */

  perpetual_enabled: boolean;
}
/**
 * AssetPolicyState stores the consensus versions for one asset policy.
 * Submitters cannot set these versions on AssetPolicy.
 */

export interface AssetPolicyState {
  /** AssetId identifies the asset whose policy versions are stored. */
  assetId: number;
  /** PolicyVersion increments on every successful policy change. */

  policyVersion: Long;
  /** LifecycleVersion increments only when the policy status changes. */

  lifecycleVersion: Long;
}
/**
 * AssetPolicyState stores the consensus versions for one asset policy.
 * Submitters cannot set these versions on AssetPolicy.
 */

export interface AssetPolicyStateSDKType {
  /** AssetId identifies the asset whose policy versions are stored. */
  asset_id: number;
  /** PolicyVersion increments on every successful policy change. */

  policy_version: Long;
  /** LifecycleVersion increments only when the policy status changes. */

  lifecycle_version: Long;
}
/** AssetLifecycleTask is the asset-owned schedule for Spot pair transitions. */

export interface AssetLifecycleTask {
  /** AssetId identifies the asset that owns this task. */
  assetId: number;
  /** TargetLifecycleVersion must match AssetPolicyState.lifecycle_version. */

  targetLifecycleVersion: Long;
  /** TargetStatus is the asset status this task applies to Spot pairs. */

  targetStatus: AssetPolicyStatus;
  /** NextClobPairId is the next Spot pair id for this asset. */

  nextClobPairId: number;
  /** Completed reports that every referenced Spot pair has been visited. */

  completed: boolean;
}
/** AssetLifecycleTask is the asset-owned schedule for Spot pair transitions. */

export interface AssetLifecycleTaskSDKType {
  /** AssetId identifies the asset that owns this task. */
  asset_id: number;
  /** TargetLifecycleVersion must match AssetPolicyState.lifecycle_version. */

  target_lifecycle_version: Long;
  /** TargetStatus is the asset status this task applies to Spot pairs. */

  target_status: AssetPolicyStatusSDKType;
  /** NextClobPairId is the next Spot pair id for this asset. */

  next_clob_pair_id: number;
  /** Completed reports that every referenced Spot pair has been visited. */

  completed: boolean;
}
/** AssetLifecycleSchedulerCursor is the next asset id to service. */

export interface AssetLifecycleSchedulerCursor {
  /** NextAssetId is the first asset considered in the next block. */
  nextAssetId: number;
}
/** AssetLifecycleSchedulerCursor is the next asset id to service. */

export interface AssetLifecycleSchedulerCursorSDKType {
  /** NextAssetId is the first asset considered in the next block. */
  next_asset_id: number;
}

function createBaseAssetPolicy(): AssetPolicy {
  return {
    assetId: 0,
    status: 0,
    depositsEnabled: false,
    withdrawalsEnabled: false,
    spotTradingEnabled: false,
    perpetualEnabled: false
  };
}

export const AssetPolicy = {
  encode(message: AssetPolicy, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.assetId !== 0) {
      writer.uint32(8).uint32(message.assetId);
    }

    if (message.status !== 0) {
      writer.uint32(16).int32(message.status);
    }

    if (message.depositsEnabled === true) {
      writer.uint32(24).bool(message.depositsEnabled);
    }

    if (message.withdrawalsEnabled === true) {
      writer.uint32(32).bool(message.withdrawalsEnabled);
    }

    if (message.spotTradingEnabled === true) {
      writer.uint32(40).bool(message.spotTradingEnabled);
    }

    if (message.perpetualEnabled === true) {
      writer.uint32(48).bool(message.perpetualEnabled);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): AssetPolicy {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseAssetPolicy();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.assetId = reader.uint32();
          break;

        case 2:
          message.status = (reader.int32() as any);
          break;

        case 3:
          message.depositsEnabled = reader.bool();
          break;

        case 4:
          message.withdrawalsEnabled = reader.bool();
          break;

        case 5:
          message.spotTradingEnabled = reader.bool();
          break;

        case 6:
          message.perpetualEnabled = reader.bool();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<AssetPolicy>): AssetPolicy {
    const message = createBaseAssetPolicy();
    message.assetId = object.assetId ?? 0;
    message.status = object.status ?? 0;
    message.depositsEnabled = object.depositsEnabled ?? false;
    message.withdrawalsEnabled = object.withdrawalsEnabled ?? false;
    message.spotTradingEnabled = object.spotTradingEnabled ?? false;
    message.perpetualEnabled = object.perpetualEnabled ?? false;
    return message;
  }

};

function createBaseAssetPolicyState(): AssetPolicyState {
  return {
    assetId: 0,
    policyVersion: Long.UZERO,
    lifecycleVersion: Long.UZERO
  };
}

export const AssetPolicyState = {
  encode(message: AssetPolicyState, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.assetId !== 0) {
      writer.uint32(8).uint32(message.assetId);
    }

    if (!message.policyVersion.isZero()) {
      writer.uint32(16).uint64(message.policyVersion);
    }

    if (!message.lifecycleVersion.isZero()) {
      writer.uint32(24).uint64(message.lifecycleVersion);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): AssetPolicyState {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseAssetPolicyState();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.assetId = reader.uint32();
          break;

        case 2:
          message.policyVersion = (reader.uint64() as Long);
          break;

        case 3:
          message.lifecycleVersion = (reader.uint64() as Long);
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<AssetPolicyState>): AssetPolicyState {
    const message = createBaseAssetPolicyState();
    message.assetId = object.assetId ?? 0;
    message.policyVersion = object.policyVersion !== undefined && object.policyVersion !== null ? Long.fromValue(object.policyVersion) : Long.UZERO;
    message.lifecycleVersion = object.lifecycleVersion !== undefined && object.lifecycleVersion !== null ? Long.fromValue(object.lifecycleVersion) : Long.UZERO;
    return message;
  }

};

function createBaseAssetLifecycleTask(): AssetLifecycleTask {
  return {
    assetId: 0,
    targetLifecycleVersion: Long.UZERO,
    targetStatus: 0,
    nextClobPairId: 0,
    completed: false
  };
}

export const AssetLifecycleTask = {
  encode(message: AssetLifecycleTask, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.assetId !== 0) {
      writer.uint32(8).uint32(message.assetId);
    }

    if (!message.targetLifecycleVersion.isZero()) {
      writer.uint32(16).uint64(message.targetLifecycleVersion);
    }

    if (message.targetStatus !== 0) {
      writer.uint32(24).int32(message.targetStatus);
    }

    if (message.nextClobPairId !== 0) {
      writer.uint32(32).uint32(message.nextClobPairId);
    }

    if (message.completed === true) {
      writer.uint32(40).bool(message.completed);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): AssetLifecycleTask {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseAssetLifecycleTask();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.assetId = reader.uint32();
          break;

        case 2:
          message.targetLifecycleVersion = (reader.uint64() as Long);
          break;

        case 3:
          message.targetStatus = (reader.int32() as any);
          break;

        case 4:
          message.nextClobPairId = reader.uint32();
          break;

        case 5:
          message.completed = reader.bool();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<AssetLifecycleTask>): AssetLifecycleTask {
    const message = createBaseAssetLifecycleTask();
    message.assetId = object.assetId ?? 0;
    message.targetLifecycleVersion = object.targetLifecycleVersion !== undefined && object.targetLifecycleVersion !== null ? Long.fromValue(object.targetLifecycleVersion) : Long.UZERO;
    message.targetStatus = object.targetStatus ?? 0;
    message.nextClobPairId = object.nextClobPairId ?? 0;
    message.completed = object.completed ?? false;
    return message;
  }

};

function createBaseAssetLifecycleSchedulerCursor(): AssetLifecycleSchedulerCursor {
  return {
    nextAssetId: 0
  };
}

export const AssetLifecycleSchedulerCursor = {
  encode(message: AssetLifecycleSchedulerCursor, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.nextAssetId !== 0) {
      writer.uint32(8).uint32(message.nextAssetId);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): AssetLifecycleSchedulerCursor {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseAssetLifecycleSchedulerCursor();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.nextAssetId = reader.uint32();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<AssetLifecycleSchedulerCursor>): AssetLifecycleSchedulerCursor {
    const message = createBaseAssetLifecycleSchedulerCursor();
    message.nextAssetId = object.nextAssetId ?? 0;
    return message;
  }

};