import * as _m0 from "protobufjs/minimal";
import { DeepPartial, Long } from "../../../../helpers";
/** AccountRef contains public committed event facts. */

export interface AccountRef {
  owner: string;
  number: number;
  accountType: number;
  endpointKind: string;
}
/** AccountRef contains public committed event facts. */

export interface AccountRefSDKType {
  owner: string;
  number: number;
  account_type: number;
  endpoint_kind: string;
}
/** BusinessAccountEventV1 contains public committed event facts. */

export interface BusinessAccountEventV1 {
  account?: AccountRef;
  transition: string;
}
/** BusinessAccountEventV1 contains public committed event facts. */

export interface BusinessAccountEventV1SDKType {
  account?: AccountRefSDKType;
  transition: string;
}
/** BusinessBalanceEventV1 contains public committed event facts. */

export interface BusinessBalanceEventV1 {
  account?: AccountRef;
  assetId: number;
  totalQuantums: string;
  statefulReservedQuantums: string;
  orderEpoch: Long;
}
/** BusinessBalanceEventV1 contains public committed event facts. */

export interface BusinessBalanceEventV1SDKType {
  account?: AccountRefSDKType;
  asset_id: number;
  total_quantums: string;
  stateful_reserved_quantums: string;
  order_epoch: Long;
}
/** BusinessTransferEventV1 contains public committed event facts. */

export interface BusinessTransferEventV1 {
  sender?: AccountRef;
  recipient?: AccountRef;
  assetId: number;
  amountQuantums: string;
  reason: string;
  legacyTransferEmitted: boolean;
}
/** BusinessTransferEventV1 contains public committed event facts. */

export interface BusinessTransferEventV1SDKType {
  sender?: AccountRefSDKType;
  recipient?: AccountRefSDKType;
  asset_id: number;
  amount_quantums: string;
  reason: string;
  legacy_transfer_emitted: boolean;
}
/** SpotOrderRef contains public committed event facts. */

export interface SpotOrderRef {
  account?: AccountRef;
  clientId: number;
  orderFlags: number;
  clobPairId: number;
}
/** SpotOrderRef contains public committed event facts. */

export interface SpotOrderRefSDKType {
  account?: AccountRefSDKType;
  client_id: number;
  order_flags: number;
  clob_pair_id: number;
}
/** SpotOrderEventV1 contains public committed event facts. */

export interface SpotOrderEventV1 {
  order?: SpotOrderRef;
  side: number;
  quantums: string;
  subticks: string;
  totalFilled: string;
  remainingQuantums: string;
  transition: string;
  reason: string;
  goodTilBlockTime: Long;
  orderEpoch: Long;
  maxTradingFeePpm: number;
  snapshotAvailable: boolean;
}
/** SpotOrderEventV1 contains public committed event facts. */

export interface SpotOrderEventV1SDKType {
  order?: SpotOrderRefSDKType;
  side: number;
  quantums: string;
  subticks: string;
  total_filled: string;
  remaining_quantums: string;
  transition: string;
  reason: string;
  good_til_block_time: Long;
  order_epoch: Long;
  max_trading_fee_ppm: number;
  snapshot_available: boolean;
}
/** SpotFillEventV1 contains public committed event facts. */

export interface SpotFillEventV1 {
  makerOrder?: SpotOrderRef;
  takerOrder?: SpotOrderRef;
  baseAssetId: number;
  quoteAssetId: number;
  baseQuantums: string;
  quoteQuantums: string;
  makerFeeQuoteQuantums: string;
  takerFeeQuoteQuantums: string;
  tradingFeePpm: number;
  totalFilledMaker: string;
  totalFilledTaker: string;
}
/** SpotFillEventV1 contains public committed event facts. */

export interface SpotFillEventV1SDKType {
  maker_order?: SpotOrderRefSDKType;
  taker_order?: SpotOrderRefSDKType;
  base_asset_id: number;
  quote_asset_id: number;
  base_quantums: string;
  quote_quantums: string;
  maker_fee_quote_quantums: string;
  taker_fee_quote_quantums: string;
  trading_fee_ppm: number;
  total_filled_maker: string;
  total_filled_taker: string;
}
/** SpotOperationSkippedEventV1 contains public committed event facts. */

export interface SpotOperationSkippedEventV1 {
  order?: SpotOrderRef;
  operationIndex: number;
  reason: string;
}
/** SpotOperationSkippedEventV1 contains public committed event facts. */

export interface SpotOperationSkippedEventV1SDKType {
  order?: SpotOrderRefSDKType;
  operation_index: number;
  reason: string;
}
/** SpotAssetPolicyEventV1 contains public committed event facts. */

export interface SpotAssetPolicyEventV1 {
  assetId: number;
  status: number;
  depositsEnabled: boolean;
  withdrawalsEnabled: boolean;
  spotTradingEnabled: boolean;
  perpetualEnabled: boolean;
  policyVersion: Long;
  lifecycleVersion: Long;
}
/** SpotAssetPolicyEventV1 contains public committed event facts. */

export interface SpotAssetPolicyEventV1SDKType {
  asset_id: number;
  status: number;
  deposits_enabled: boolean;
  withdrawals_enabled: boolean;
  spot_trading_enabled: boolean;
  perpetual_enabled: boolean;
  policy_version: Long;
  lifecycle_version: Long;
}
/** SpotMarketEventV1 contains public committed event facts. */

export interface SpotMarketEventV1 {
  clobPairId: number;
  baseAssetId: number;
  quoteAssetId: number;
  status: number;
  pauseSource: number;
  finalSettlementStarted: boolean;
  stepBaseQuantums: string;
  subticksPerTick: string;
  quantumConversionExponent: number;
  delistCompleted: boolean;
  delistNextOrder?: SpotOrderRef;
}
/** SpotMarketEventV1 contains public committed event facts. */

export interface SpotMarketEventV1SDKType {
  clob_pair_id: number;
  base_asset_id: number;
  quote_asset_id: number;
  status: number;
  pause_source: number;
  final_settlement_started: boolean;
  step_base_quantums: string;
  subticks_per_tick: string;
  quantum_conversion_exponent: number;
  delist_completed: boolean;
  delist_next_order?: SpotOrderRefSDKType;
}

function createBaseAccountRef(): AccountRef {
  return {
    owner: "",
    number: 0,
    accountType: 0,
    endpointKind: ""
  };
}

export const AccountRef = {
  encode(message: AccountRef, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.owner !== "") {
      writer.uint32(10).string(message.owner);
    }

    if (message.number !== 0) {
      writer.uint32(16).uint32(message.number);
    }

    if (message.accountType !== 0) {
      writer.uint32(24).uint32(message.accountType);
    }

    if (message.endpointKind !== "") {
      writer.uint32(34).string(message.endpointKind);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): AccountRef {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseAccountRef();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.owner = reader.string();
          break;

        case 2:
          message.number = reader.uint32();
          break;

        case 3:
          message.accountType = reader.uint32();
          break;

        case 4:
          message.endpointKind = reader.string();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<AccountRef>): AccountRef {
    const message = createBaseAccountRef();
    message.owner = object.owner ?? "";
    message.number = object.number ?? 0;
    message.accountType = object.accountType ?? 0;
    message.endpointKind = object.endpointKind ?? "";
    return message;
  }

};

function createBaseBusinessAccountEventV1(): BusinessAccountEventV1 {
  return {
    account: undefined,
    transition: ""
  };
}

export const BusinessAccountEventV1 = {
  encode(message: BusinessAccountEventV1, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.account !== undefined) {
      AccountRef.encode(message.account, writer.uint32(10).fork()).ldelim();
    }

    if (message.transition !== "") {
      writer.uint32(18).string(message.transition);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): BusinessAccountEventV1 {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseBusinessAccountEventV1();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.account = AccountRef.decode(reader, reader.uint32());
          break;

        case 2:
          message.transition = reader.string();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<BusinessAccountEventV1>): BusinessAccountEventV1 {
    const message = createBaseBusinessAccountEventV1();
    message.account = object.account !== undefined && object.account !== null ? AccountRef.fromPartial(object.account) : undefined;
    message.transition = object.transition ?? "";
    return message;
  }

};

function createBaseBusinessBalanceEventV1(): BusinessBalanceEventV1 {
  return {
    account: undefined,
    assetId: 0,
    totalQuantums: "",
    statefulReservedQuantums: "",
    orderEpoch: Long.UZERO
  };
}

export const BusinessBalanceEventV1 = {
  encode(message: BusinessBalanceEventV1, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.account !== undefined) {
      AccountRef.encode(message.account, writer.uint32(10).fork()).ldelim();
    }

    if (message.assetId !== 0) {
      writer.uint32(16).uint32(message.assetId);
    }

    if (message.totalQuantums !== "") {
      writer.uint32(26).string(message.totalQuantums);
    }

    if (message.statefulReservedQuantums !== "") {
      writer.uint32(34).string(message.statefulReservedQuantums);
    }

    if (!message.orderEpoch.isZero()) {
      writer.uint32(40).uint64(message.orderEpoch);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): BusinessBalanceEventV1 {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseBusinessBalanceEventV1();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.account = AccountRef.decode(reader, reader.uint32());
          break;

        case 2:
          message.assetId = reader.uint32();
          break;

        case 3:
          message.totalQuantums = reader.string();
          break;

        case 4:
          message.statefulReservedQuantums = reader.string();
          break;

        case 5:
          message.orderEpoch = (reader.uint64() as Long);
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<BusinessBalanceEventV1>): BusinessBalanceEventV1 {
    const message = createBaseBusinessBalanceEventV1();
    message.account = object.account !== undefined && object.account !== null ? AccountRef.fromPartial(object.account) : undefined;
    message.assetId = object.assetId ?? 0;
    message.totalQuantums = object.totalQuantums ?? "";
    message.statefulReservedQuantums = object.statefulReservedQuantums ?? "";
    message.orderEpoch = object.orderEpoch !== undefined && object.orderEpoch !== null ? Long.fromValue(object.orderEpoch) : Long.UZERO;
    return message;
  }

};

function createBaseBusinessTransferEventV1(): BusinessTransferEventV1 {
  return {
    sender: undefined,
    recipient: undefined,
    assetId: 0,
    amountQuantums: "",
    reason: "",
    legacyTransferEmitted: false
  };
}

export const BusinessTransferEventV1 = {
  encode(message: BusinessTransferEventV1, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.sender !== undefined) {
      AccountRef.encode(message.sender, writer.uint32(10).fork()).ldelim();
    }

    if (message.recipient !== undefined) {
      AccountRef.encode(message.recipient, writer.uint32(18).fork()).ldelim();
    }

    if (message.assetId !== 0) {
      writer.uint32(24).uint32(message.assetId);
    }

    if (message.amountQuantums !== "") {
      writer.uint32(34).string(message.amountQuantums);
    }

    if (message.reason !== "") {
      writer.uint32(42).string(message.reason);
    }

    if (message.legacyTransferEmitted === true) {
      writer.uint32(48).bool(message.legacyTransferEmitted);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): BusinessTransferEventV1 {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseBusinessTransferEventV1();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.sender = AccountRef.decode(reader, reader.uint32());
          break;

        case 2:
          message.recipient = AccountRef.decode(reader, reader.uint32());
          break;

        case 3:
          message.assetId = reader.uint32();
          break;

        case 4:
          message.amountQuantums = reader.string();
          break;

        case 5:
          message.reason = reader.string();
          break;

        case 6:
          message.legacyTransferEmitted = reader.bool();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<BusinessTransferEventV1>): BusinessTransferEventV1 {
    const message = createBaseBusinessTransferEventV1();
    message.sender = object.sender !== undefined && object.sender !== null ? AccountRef.fromPartial(object.sender) : undefined;
    message.recipient = object.recipient !== undefined && object.recipient !== null ? AccountRef.fromPartial(object.recipient) : undefined;
    message.assetId = object.assetId ?? 0;
    message.amountQuantums = object.amountQuantums ?? "";
    message.reason = object.reason ?? "";
    message.legacyTransferEmitted = object.legacyTransferEmitted ?? false;
    return message;
  }

};

function createBaseSpotOrderRef(): SpotOrderRef {
  return {
    account: undefined,
    clientId: 0,
    orderFlags: 0,
    clobPairId: 0
  };
}

export const SpotOrderRef = {
  encode(message: SpotOrderRef, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.account !== undefined) {
      AccountRef.encode(message.account, writer.uint32(10).fork()).ldelim();
    }

    if (message.clientId !== 0) {
      writer.uint32(16).uint32(message.clientId);
    }

    if (message.orderFlags !== 0) {
      writer.uint32(24).uint32(message.orderFlags);
    }

    if (message.clobPairId !== 0) {
      writer.uint32(32).uint32(message.clobPairId);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): SpotOrderRef {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseSpotOrderRef();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.account = AccountRef.decode(reader, reader.uint32());
          break;

        case 2:
          message.clientId = reader.uint32();
          break;

        case 3:
          message.orderFlags = reader.uint32();
          break;

        case 4:
          message.clobPairId = reader.uint32();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<SpotOrderRef>): SpotOrderRef {
    const message = createBaseSpotOrderRef();
    message.account = object.account !== undefined && object.account !== null ? AccountRef.fromPartial(object.account) : undefined;
    message.clientId = object.clientId ?? 0;
    message.orderFlags = object.orderFlags ?? 0;
    message.clobPairId = object.clobPairId ?? 0;
    return message;
  }

};

function createBaseSpotOrderEventV1(): SpotOrderEventV1 {
  return {
    order: undefined,
    side: 0,
    quantums: "",
    subticks: "",
    totalFilled: "",
    remainingQuantums: "",
    transition: "",
    reason: "",
    goodTilBlockTime: Long.UZERO,
    orderEpoch: Long.UZERO,
    maxTradingFeePpm: 0,
    snapshotAvailable: false
  };
}

export const SpotOrderEventV1 = {
  encode(message: SpotOrderEventV1, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.order !== undefined) {
      SpotOrderRef.encode(message.order, writer.uint32(10).fork()).ldelim();
    }

    if (message.side !== 0) {
      writer.uint32(16).uint32(message.side);
    }

    if (message.quantums !== "") {
      writer.uint32(26).string(message.quantums);
    }

    if (message.subticks !== "") {
      writer.uint32(34).string(message.subticks);
    }

    if (message.totalFilled !== "") {
      writer.uint32(42).string(message.totalFilled);
    }

    if (message.remainingQuantums !== "") {
      writer.uint32(50).string(message.remainingQuantums);
    }

    if (message.transition !== "") {
      writer.uint32(58).string(message.transition);
    }

    if (message.reason !== "") {
      writer.uint32(66).string(message.reason);
    }

    if (!message.goodTilBlockTime.isZero()) {
      writer.uint32(72).uint64(message.goodTilBlockTime);
    }

    if (!message.orderEpoch.isZero()) {
      writer.uint32(80).uint64(message.orderEpoch);
    }

    if (message.maxTradingFeePpm !== 0) {
      writer.uint32(88).uint32(message.maxTradingFeePpm);
    }

    if (message.snapshotAvailable === true) {
      writer.uint32(96).bool(message.snapshotAvailable);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): SpotOrderEventV1 {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseSpotOrderEventV1();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.order = SpotOrderRef.decode(reader, reader.uint32());
          break;

        case 2:
          message.side = reader.uint32();
          break;

        case 3:
          message.quantums = reader.string();
          break;

        case 4:
          message.subticks = reader.string();
          break;

        case 5:
          message.totalFilled = reader.string();
          break;

        case 6:
          message.remainingQuantums = reader.string();
          break;

        case 7:
          message.transition = reader.string();
          break;

        case 8:
          message.reason = reader.string();
          break;

        case 9:
          message.goodTilBlockTime = (reader.uint64() as Long);
          break;

        case 10:
          message.orderEpoch = (reader.uint64() as Long);
          break;

        case 11:
          message.maxTradingFeePpm = reader.uint32();
          break;

        case 12:
          message.snapshotAvailable = reader.bool();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<SpotOrderEventV1>): SpotOrderEventV1 {
    const message = createBaseSpotOrderEventV1();
    message.order = object.order !== undefined && object.order !== null ? SpotOrderRef.fromPartial(object.order) : undefined;
    message.side = object.side ?? 0;
    message.quantums = object.quantums ?? "";
    message.subticks = object.subticks ?? "";
    message.totalFilled = object.totalFilled ?? "";
    message.remainingQuantums = object.remainingQuantums ?? "";
    message.transition = object.transition ?? "";
    message.reason = object.reason ?? "";
    message.goodTilBlockTime = object.goodTilBlockTime !== undefined && object.goodTilBlockTime !== null ? Long.fromValue(object.goodTilBlockTime) : Long.UZERO;
    message.orderEpoch = object.orderEpoch !== undefined && object.orderEpoch !== null ? Long.fromValue(object.orderEpoch) : Long.UZERO;
    message.maxTradingFeePpm = object.maxTradingFeePpm ?? 0;
    message.snapshotAvailable = object.snapshotAvailable ?? false;
    return message;
  }

};

function createBaseSpotFillEventV1(): SpotFillEventV1 {
  return {
    makerOrder: undefined,
    takerOrder: undefined,
    baseAssetId: 0,
    quoteAssetId: 0,
    baseQuantums: "",
    quoteQuantums: "",
    makerFeeQuoteQuantums: "",
    takerFeeQuoteQuantums: "",
    tradingFeePpm: 0,
    totalFilledMaker: "",
    totalFilledTaker: ""
  };
}

export const SpotFillEventV1 = {
  encode(message: SpotFillEventV1, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.makerOrder !== undefined) {
      SpotOrderRef.encode(message.makerOrder, writer.uint32(10).fork()).ldelim();
    }

    if (message.takerOrder !== undefined) {
      SpotOrderRef.encode(message.takerOrder, writer.uint32(18).fork()).ldelim();
    }

    if (message.baseAssetId !== 0) {
      writer.uint32(24).uint32(message.baseAssetId);
    }

    if (message.quoteAssetId !== 0) {
      writer.uint32(32).uint32(message.quoteAssetId);
    }

    if (message.baseQuantums !== "") {
      writer.uint32(42).string(message.baseQuantums);
    }

    if (message.quoteQuantums !== "") {
      writer.uint32(50).string(message.quoteQuantums);
    }

    if (message.makerFeeQuoteQuantums !== "") {
      writer.uint32(58).string(message.makerFeeQuoteQuantums);
    }

    if (message.takerFeeQuoteQuantums !== "") {
      writer.uint32(66).string(message.takerFeeQuoteQuantums);
    }

    if (message.tradingFeePpm !== 0) {
      writer.uint32(72).uint32(message.tradingFeePpm);
    }

    if (message.totalFilledMaker !== "") {
      writer.uint32(82).string(message.totalFilledMaker);
    }

    if (message.totalFilledTaker !== "") {
      writer.uint32(90).string(message.totalFilledTaker);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): SpotFillEventV1 {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseSpotFillEventV1();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.makerOrder = SpotOrderRef.decode(reader, reader.uint32());
          break;

        case 2:
          message.takerOrder = SpotOrderRef.decode(reader, reader.uint32());
          break;

        case 3:
          message.baseAssetId = reader.uint32();
          break;

        case 4:
          message.quoteAssetId = reader.uint32();
          break;

        case 5:
          message.baseQuantums = reader.string();
          break;

        case 6:
          message.quoteQuantums = reader.string();
          break;

        case 7:
          message.makerFeeQuoteQuantums = reader.string();
          break;

        case 8:
          message.takerFeeQuoteQuantums = reader.string();
          break;

        case 9:
          message.tradingFeePpm = reader.uint32();
          break;

        case 10:
          message.totalFilledMaker = reader.string();
          break;

        case 11:
          message.totalFilledTaker = reader.string();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<SpotFillEventV1>): SpotFillEventV1 {
    const message = createBaseSpotFillEventV1();
    message.makerOrder = object.makerOrder !== undefined && object.makerOrder !== null ? SpotOrderRef.fromPartial(object.makerOrder) : undefined;
    message.takerOrder = object.takerOrder !== undefined && object.takerOrder !== null ? SpotOrderRef.fromPartial(object.takerOrder) : undefined;
    message.baseAssetId = object.baseAssetId ?? 0;
    message.quoteAssetId = object.quoteAssetId ?? 0;
    message.baseQuantums = object.baseQuantums ?? "";
    message.quoteQuantums = object.quoteQuantums ?? "";
    message.makerFeeQuoteQuantums = object.makerFeeQuoteQuantums ?? "";
    message.takerFeeQuoteQuantums = object.takerFeeQuoteQuantums ?? "";
    message.tradingFeePpm = object.tradingFeePpm ?? 0;
    message.totalFilledMaker = object.totalFilledMaker ?? "";
    message.totalFilledTaker = object.totalFilledTaker ?? "";
    return message;
  }

};

function createBaseSpotOperationSkippedEventV1(): SpotOperationSkippedEventV1 {
  return {
    order: undefined,
    operationIndex: 0,
    reason: ""
  };
}

export const SpotOperationSkippedEventV1 = {
  encode(message: SpotOperationSkippedEventV1, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.order !== undefined) {
      SpotOrderRef.encode(message.order, writer.uint32(10).fork()).ldelim();
    }

    if (message.operationIndex !== 0) {
      writer.uint32(16).uint32(message.operationIndex);
    }

    if (message.reason !== "") {
      writer.uint32(26).string(message.reason);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): SpotOperationSkippedEventV1 {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseSpotOperationSkippedEventV1();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.order = SpotOrderRef.decode(reader, reader.uint32());
          break;

        case 2:
          message.operationIndex = reader.uint32();
          break;

        case 3:
          message.reason = reader.string();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<SpotOperationSkippedEventV1>): SpotOperationSkippedEventV1 {
    const message = createBaseSpotOperationSkippedEventV1();
    message.order = object.order !== undefined && object.order !== null ? SpotOrderRef.fromPartial(object.order) : undefined;
    message.operationIndex = object.operationIndex ?? 0;
    message.reason = object.reason ?? "";
    return message;
  }

};

function createBaseSpotAssetPolicyEventV1(): SpotAssetPolicyEventV1 {
  return {
    assetId: 0,
    status: 0,
    depositsEnabled: false,
    withdrawalsEnabled: false,
    spotTradingEnabled: false,
    perpetualEnabled: false,
    policyVersion: Long.UZERO,
    lifecycleVersion: Long.UZERO
  };
}

export const SpotAssetPolicyEventV1 = {
  encode(message: SpotAssetPolicyEventV1, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.assetId !== 0) {
      writer.uint32(8).uint32(message.assetId);
    }

    if (message.status !== 0) {
      writer.uint32(16).uint32(message.status);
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

    if (!message.policyVersion.isZero()) {
      writer.uint32(56).uint64(message.policyVersion);
    }

    if (!message.lifecycleVersion.isZero()) {
      writer.uint32(64).uint64(message.lifecycleVersion);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): SpotAssetPolicyEventV1 {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseSpotAssetPolicyEventV1();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.assetId = reader.uint32();
          break;

        case 2:
          message.status = reader.uint32();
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

        case 7:
          message.policyVersion = (reader.uint64() as Long);
          break;

        case 8:
          message.lifecycleVersion = (reader.uint64() as Long);
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<SpotAssetPolicyEventV1>): SpotAssetPolicyEventV1 {
    const message = createBaseSpotAssetPolicyEventV1();
    message.assetId = object.assetId ?? 0;
    message.status = object.status ?? 0;
    message.depositsEnabled = object.depositsEnabled ?? false;
    message.withdrawalsEnabled = object.withdrawalsEnabled ?? false;
    message.spotTradingEnabled = object.spotTradingEnabled ?? false;
    message.perpetualEnabled = object.perpetualEnabled ?? false;
    message.policyVersion = object.policyVersion !== undefined && object.policyVersion !== null ? Long.fromValue(object.policyVersion) : Long.UZERO;
    message.lifecycleVersion = object.lifecycleVersion !== undefined && object.lifecycleVersion !== null ? Long.fromValue(object.lifecycleVersion) : Long.UZERO;
    return message;
  }

};

function createBaseSpotMarketEventV1(): SpotMarketEventV1 {
  return {
    clobPairId: 0,
    baseAssetId: 0,
    quoteAssetId: 0,
    status: 0,
    pauseSource: 0,
    finalSettlementStarted: false,
    stepBaseQuantums: "",
    subticksPerTick: "",
    quantumConversionExponent: 0,
    delistCompleted: false,
    delistNextOrder: undefined
  };
}

export const SpotMarketEventV1 = {
  encode(message: SpotMarketEventV1, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.clobPairId !== 0) {
      writer.uint32(8).uint32(message.clobPairId);
    }

    if (message.baseAssetId !== 0) {
      writer.uint32(16).uint32(message.baseAssetId);
    }

    if (message.quoteAssetId !== 0) {
      writer.uint32(24).uint32(message.quoteAssetId);
    }

    if (message.status !== 0) {
      writer.uint32(32).uint32(message.status);
    }

    if (message.pauseSource !== 0) {
      writer.uint32(40).uint32(message.pauseSource);
    }

    if (message.finalSettlementStarted === true) {
      writer.uint32(48).bool(message.finalSettlementStarted);
    }

    if (message.stepBaseQuantums !== "") {
      writer.uint32(58).string(message.stepBaseQuantums);
    }

    if (message.subticksPerTick !== "") {
      writer.uint32(66).string(message.subticksPerTick);
    }

    if (message.quantumConversionExponent !== 0) {
      writer.uint32(72).int32(message.quantumConversionExponent);
    }

    if (message.delistCompleted === true) {
      writer.uint32(80).bool(message.delistCompleted);
    }

    if (message.delistNextOrder !== undefined) {
      SpotOrderRef.encode(message.delistNextOrder, writer.uint32(90).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): SpotMarketEventV1 {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseSpotMarketEventV1();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.clobPairId = reader.uint32();
          break;

        case 2:
          message.baseAssetId = reader.uint32();
          break;

        case 3:
          message.quoteAssetId = reader.uint32();
          break;

        case 4:
          message.status = reader.uint32();
          break;

        case 5:
          message.pauseSource = reader.uint32();
          break;

        case 6:
          message.finalSettlementStarted = reader.bool();
          break;

        case 7:
          message.stepBaseQuantums = reader.string();
          break;

        case 8:
          message.subticksPerTick = reader.string();
          break;

        case 9:
          message.quantumConversionExponent = reader.int32();
          break;

        case 10:
          message.delistCompleted = reader.bool();
          break;

        case 11:
          message.delistNextOrder = SpotOrderRef.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<SpotMarketEventV1>): SpotMarketEventV1 {
    const message = createBaseSpotMarketEventV1();
    message.clobPairId = object.clobPairId ?? 0;
    message.baseAssetId = object.baseAssetId ?? 0;
    message.quoteAssetId = object.quoteAssetId ?? 0;
    message.status = object.status ?? 0;
    message.pauseSource = object.pauseSource ?? 0;
    message.finalSettlementStarted = object.finalSettlementStarted ?? false;
    message.stepBaseQuantums = object.stepBaseQuantums ?? "";
    message.subticksPerTick = object.subticksPerTick ?? "";
    message.quantumConversionExponent = object.quantumConversionExponent ?? 0;
    message.delistCompleted = object.delistCompleted ?? false;
    message.delistNextOrder = object.delistNextOrder !== undefined && object.delistNextOrder !== null ? SpotOrderRef.fromPartial(object.delistNextOrder) : undefined;
    return message;
  }

};