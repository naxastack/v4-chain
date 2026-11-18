import { ClobPair, ClobPairSDKType } from "./clob_pair";
import { LiquidationsConfig, LiquidationsConfigSDKType } from "./liquidations_config";
import { BlockRateLimitConfiguration, BlockRateLimitConfigurationSDKType } from "./block_rate_limit_config";
import { EquityTierLimitConfiguration, EquityTierLimitConfigurationSDKType } from "./equity_tier_limit_config";
import { SpotResourceParams, SpotResourceParamsSDKType } from "./spot_resource_params";
import { StatefulSpotReservation, StatefulSpotReservationSDKType } from "./stateful_spot_reservation";
import { OrderId, OrderIdSDKType } from "./order";
import * as _m0 from "protobufjs/minimal";
import { DeepPartial } from "../../helpers";
/**
 * SpotPairPauseSource is the genesis encoding of why a Spot market is paused.
 * Numeric values match the consensus store encoding.
 */

export enum SpotPairPauseSource {
  SPOT_PAIR_PAUSE_SOURCE_NONE = 0,
  SPOT_PAIR_PAUSE_SOURCE_AUTO = 1,
  SPOT_PAIR_PAUSE_SOURCE_MANUAL = 2,
  UNRECOGNIZED = -1,
}
/**
 * SpotPairPauseSource is the genesis encoding of why a Spot market is paused.
 * Numeric values match the consensus store encoding.
 */

export enum SpotPairPauseSourceSDKType {
  SPOT_PAIR_PAUSE_SOURCE_NONE = 0,
  SPOT_PAIR_PAUSE_SOURCE_AUTO = 1,
  SPOT_PAIR_PAUSE_SOURCE_MANUAL = 2,
  UNRECOGNIZED = -1,
}
export function spotPairPauseSourceFromJSON(object: any): SpotPairPauseSource {
  switch (object) {
    case 0:
    case "SPOT_PAIR_PAUSE_SOURCE_NONE":
      return SpotPairPauseSource.SPOT_PAIR_PAUSE_SOURCE_NONE;

    case 1:
    case "SPOT_PAIR_PAUSE_SOURCE_AUTO":
      return SpotPairPauseSource.SPOT_PAIR_PAUSE_SOURCE_AUTO;

    case 2:
    case "SPOT_PAIR_PAUSE_SOURCE_MANUAL":
      return SpotPairPauseSource.SPOT_PAIR_PAUSE_SOURCE_MANUAL;

    case -1:
    case "UNRECOGNIZED":
    default:
      return SpotPairPauseSource.UNRECOGNIZED;
  }
}
export function spotPairPauseSourceToJSON(object: SpotPairPauseSource): string {
  switch (object) {
    case SpotPairPauseSource.SPOT_PAIR_PAUSE_SOURCE_NONE:
      return "SPOT_PAIR_PAUSE_SOURCE_NONE";

    case SpotPairPauseSource.SPOT_PAIR_PAUSE_SOURCE_AUTO:
      return "SPOT_PAIR_PAUSE_SOURCE_AUTO";

    case SpotPairPauseSource.SPOT_PAIR_PAUSE_SOURCE_MANUAL:
      return "SPOT_PAIR_PAUSE_SOURCE_MANUAL";

    case SpotPairPauseSource.UNRECOGNIZED:
    default:
      return "UNRECOGNIZED";
  }
}
/** GenesisState defines the clob module's genesis state. */

export interface GenesisState {
  clobPairs: ClobPair[];
  liquidationsConfig?: LiquidationsConfig;
  blockRateLimitConfig?: BlockRateLimitConfiguration;
  equityTierLimitConfig?: EquityTierLimitConfiguration;
  spotResourceParams?: SpotResourceParams;
  /** StatefulSpotReservations contains all active spot long-term reservations. */

  statefulSpotReservations: StatefulSpotReservation[];
  /**
   * SpotPairLifecycles contains pause provenance for Spot CLOB pairs.
   * The consensus store keeps a separate two-byte encoding.
   */

  spotPairLifecycles: SpotPairLifecycle[];
  /** SpotDelistCursors resumes long-term order cleanup for final settlement. */

  spotDelistCursors: SpotDelistCursor[];
  /** SpotDelistSchedulerCursor is the next Spot pair considered for delisting. */

  spotDelistSchedulerCursor?: SpotDelistSchedulerCursor;
}
/** GenesisState defines the clob module's genesis state. */

export interface GenesisStateSDKType {
  clob_pairs: ClobPairSDKType[];
  liquidations_config?: LiquidationsConfigSDKType;
  block_rate_limit_config?: BlockRateLimitConfigurationSDKType;
  equity_tier_limit_config?: EquityTierLimitConfigurationSDKType;
  spot_resource_params?: SpotResourceParamsSDKType;
  /** StatefulSpotReservations contains all active spot long-term reservations. */

  stateful_spot_reservations: StatefulSpotReservationSDKType[];
  /**
   * SpotPairLifecycles contains pause provenance for Spot CLOB pairs.
   * The consensus store keeps a separate two-byte encoding.
   */

  spot_pair_lifecycles: SpotPairLifecycleSDKType[];
  /** SpotDelistCursors resumes long-term order cleanup for final settlement. */

  spot_delist_cursors: SpotDelistCursorSDKType[];
  /** SpotDelistSchedulerCursor is the next Spot pair considered for delisting. */

  spot_delist_scheduler_cursor?: SpotDelistSchedulerCursorSDKType;
}
/** SpotPairLifecycle is the genesis record for one Spot CLOB pair. */

export interface SpotPairLifecycle {
  clobPairId: number;
  pauseSource: SpotPairPauseSource;
  finalSettlementStarted: boolean;
}
/** SpotPairLifecycle is the genesis record for one Spot CLOB pair. */

export interface SpotPairLifecycleSDKType {
  clob_pair_id: number;
  pause_source: SpotPairPauseSourceSDKType;
  final_settlement_started: boolean;
}
/** SpotDelistCursor is the next long-term order to release for one Spot pair. */

export interface SpotDelistCursor {
  clobPairId: number;
  nextOrderId?: OrderId;
  completed: boolean;
}
/** SpotDelistCursor is the next long-term order to release for one Spot pair. */

export interface SpotDelistCursorSDKType {
  clob_pair_id: number;
  next_order_id?: OrderIdSDKType;
  completed: boolean;
}
/** SpotDelistSchedulerCursor selects the next Spot pair in the delist rotation. */

export interface SpotDelistSchedulerCursor {
  /** SpotDelistSchedulerCursor selects the next Spot pair in the delist rotation. */
  nextClobPairId: number;
}
/** SpotDelistSchedulerCursor selects the next Spot pair in the delist rotation. */

export interface SpotDelistSchedulerCursorSDKType {
  /** SpotDelistSchedulerCursor selects the next Spot pair in the delist rotation. */
  next_clob_pair_id: number;
}

function createBaseGenesisState(): GenesisState {
  return {
    clobPairs: [],
    liquidationsConfig: undefined,
    blockRateLimitConfig: undefined,
    equityTierLimitConfig: undefined,
    spotResourceParams: undefined,
    statefulSpotReservations: [],
    spotPairLifecycles: [],
    spotDelistCursors: [],
    spotDelistSchedulerCursor: undefined
  };
}

export const GenesisState = {
  encode(message: GenesisState, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    for (const v of message.clobPairs) {
      ClobPair.encode(v!, writer.uint32(10).fork()).ldelim();
    }

    if (message.liquidationsConfig !== undefined) {
      LiquidationsConfig.encode(message.liquidationsConfig, writer.uint32(18).fork()).ldelim();
    }

    if (message.blockRateLimitConfig !== undefined) {
      BlockRateLimitConfiguration.encode(message.blockRateLimitConfig, writer.uint32(26).fork()).ldelim();
    }

    if (message.equityTierLimitConfig !== undefined) {
      EquityTierLimitConfiguration.encode(message.equityTierLimitConfig, writer.uint32(34).fork()).ldelim();
    }

    if (message.spotResourceParams !== undefined) {
      SpotResourceParams.encode(message.spotResourceParams, writer.uint32(42).fork()).ldelim();
    }

    for (const v of message.statefulSpotReservations) {
      StatefulSpotReservation.encode(v!, writer.uint32(50).fork()).ldelim();
    }

    for (const v of message.spotPairLifecycles) {
      SpotPairLifecycle.encode(v!, writer.uint32(58).fork()).ldelim();
    }

    for (const v of message.spotDelistCursors) {
      SpotDelistCursor.encode(v!, writer.uint32(66).fork()).ldelim();
    }

    if (message.spotDelistSchedulerCursor !== undefined) {
      SpotDelistSchedulerCursor.encode(message.spotDelistSchedulerCursor, writer.uint32(74).fork()).ldelim();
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
          message.clobPairs.push(ClobPair.decode(reader, reader.uint32()));
          break;

        case 2:
          message.liquidationsConfig = LiquidationsConfig.decode(reader, reader.uint32());
          break;

        case 3:
          message.blockRateLimitConfig = BlockRateLimitConfiguration.decode(reader, reader.uint32());
          break;

        case 4:
          message.equityTierLimitConfig = EquityTierLimitConfiguration.decode(reader, reader.uint32());
          break;

        case 5:
          message.spotResourceParams = SpotResourceParams.decode(reader, reader.uint32());
          break;

        case 6:
          message.statefulSpotReservations.push(StatefulSpotReservation.decode(reader, reader.uint32()));
          break;

        case 7:
          message.spotPairLifecycles.push(SpotPairLifecycle.decode(reader, reader.uint32()));
          break;

        case 8:
          message.spotDelistCursors.push(SpotDelistCursor.decode(reader, reader.uint32()));
          break;

        case 9:
          message.spotDelistSchedulerCursor = SpotDelistSchedulerCursor.decode(reader, reader.uint32());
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
    message.clobPairs = object.clobPairs?.map(e => ClobPair.fromPartial(e)) || [];
    message.liquidationsConfig = object.liquidationsConfig !== undefined && object.liquidationsConfig !== null ? LiquidationsConfig.fromPartial(object.liquidationsConfig) : undefined;
    message.blockRateLimitConfig = object.blockRateLimitConfig !== undefined && object.blockRateLimitConfig !== null ? BlockRateLimitConfiguration.fromPartial(object.blockRateLimitConfig) : undefined;
    message.equityTierLimitConfig = object.equityTierLimitConfig !== undefined && object.equityTierLimitConfig !== null ? EquityTierLimitConfiguration.fromPartial(object.equityTierLimitConfig) : undefined;
    message.spotResourceParams = object.spotResourceParams !== undefined && object.spotResourceParams !== null ? SpotResourceParams.fromPartial(object.spotResourceParams) : undefined;
    message.statefulSpotReservations = object.statefulSpotReservations?.map(e => StatefulSpotReservation.fromPartial(e)) || [];
    message.spotPairLifecycles = object.spotPairLifecycles?.map(e => SpotPairLifecycle.fromPartial(e)) || [];
    message.spotDelistCursors = object.spotDelistCursors?.map(e => SpotDelistCursor.fromPartial(e)) || [];
    message.spotDelistSchedulerCursor = object.spotDelistSchedulerCursor !== undefined && object.spotDelistSchedulerCursor !== null ? SpotDelistSchedulerCursor.fromPartial(object.spotDelistSchedulerCursor) : undefined;
    return message;
  }

};

function createBaseSpotPairLifecycle(): SpotPairLifecycle {
  return {
    clobPairId: 0,
    pauseSource: 0,
    finalSettlementStarted: false
  };
}

export const SpotPairLifecycle = {
  encode(message: SpotPairLifecycle, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.clobPairId !== 0) {
      writer.uint32(8).uint32(message.clobPairId);
    }

    if (message.pauseSource !== 0) {
      writer.uint32(16).int32(message.pauseSource);
    }

    if (message.finalSettlementStarted === true) {
      writer.uint32(24).bool(message.finalSettlementStarted);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): SpotPairLifecycle {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseSpotPairLifecycle();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.clobPairId = reader.uint32();
          break;

        case 2:
          message.pauseSource = (reader.int32() as any);
          break;

        case 3:
          message.finalSettlementStarted = reader.bool();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<SpotPairLifecycle>): SpotPairLifecycle {
    const message = createBaseSpotPairLifecycle();
    message.clobPairId = object.clobPairId ?? 0;
    message.pauseSource = object.pauseSource ?? 0;
    message.finalSettlementStarted = object.finalSettlementStarted ?? false;
    return message;
  }

};

function createBaseSpotDelistCursor(): SpotDelistCursor {
  return {
    clobPairId: 0,
    nextOrderId: undefined,
    completed: false
  };
}

export const SpotDelistCursor = {
  encode(message: SpotDelistCursor, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.clobPairId !== 0) {
      writer.uint32(8).uint32(message.clobPairId);
    }

    if (message.nextOrderId !== undefined) {
      OrderId.encode(message.nextOrderId, writer.uint32(18).fork()).ldelim();
    }

    if (message.completed === true) {
      writer.uint32(24).bool(message.completed);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): SpotDelistCursor {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseSpotDelistCursor();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.clobPairId = reader.uint32();
          break;

        case 2:
          message.nextOrderId = OrderId.decode(reader, reader.uint32());
          break;

        case 3:
          message.completed = reader.bool();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<SpotDelistCursor>): SpotDelistCursor {
    const message = createBaseSpotDelistCursor();
    message.clobPairId = object.clobPairId ?? 0;
    message.nextOrderId = object.nextOrderId !== undefined && object.nextOrderId !== null ? OrderId.fromPartial(object.nextOrderId) : undefined;
    message.completed = object.completed ?? false;
    return message;
  }

};

function createBaseSpotDelistSchedulerCursor(): SpotDelistSchedulerCursor {
  return {
    nextClobPairId: 0
  };
}

export const SpotDelistSchedulerCursor = {
  encode(message: SpotDelistSchedulerCursor, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.nextClobPairId !== 0) {
      writer.uint32(8).uint32(message.nextClobPairId);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): SpotDelistSchedulerCursor {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseSpotDelistSchedulerCursor();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.nextClobPairId = reader.uint32();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<SpotDelistSchedulerCursor>): SpotDelistSchedulerCursor {
    const message = createBaseSpotDelistSchedulerCursor();
    message.nextClobPairId = object.nextClobPairId ?? 0;
    return message;
  }

};