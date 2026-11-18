import { Subaccount, SubaccountSDKType, AccountType, AccountTypeSDKType, SubaccountId, SubaccountIdSDKType } from "./subaccount";
import * as _m0 from "protobufjs/minimal";
import { DeepPartial, Long } from "../../helpers";
/** GenesisState defines the subaccounts module's genesis state. */

export interface GenesisState {
  subaccounts: Subaccount[];
  /** Explicit owner/type mappings for persisted FUNDING and SPOT accounts. */

  typedSubaccounts: TypedSubaccount[];
  /** Next monotonic business subaccount number for each owner. */

  businessNumberCursors: BusinessSubaccountNumberCursor[];
  /** Persisted short-term order epochs for SPOT payment assets. */

  spotOrderEpochs: SpotOrderEpoch[];
}
/** GenesisState defines the subaccounts module's genesis state. */

export interface GenesisStateSDKType {
  subaccounts: SubaccountSDKType[];
  /** Explicit owner/type mappings for persisted FUNDING and SPOT accounts. */

  typed_subaccounts: TypedSubaccountSDKType[];
  /** Next monotonic business subaccount number for each owner. */

  business_number_cursors: BusinessSubaccountNumberCursorSDKType[];
  /** Persisted short-term order epochs for SPOT payment assets. */

  spot_order_epochs: SpotOrderEpochSDKType[];
}
/** TypedSubaccount records the unique owner/type mapping. */

export interface TypedSubaccount {
  owner: string;
  accountType: AccountType;
  subaccountId?: SubaccountId;
}
/** TypedSubaccount records the unique owner/type mapping. */

export interface TypedSubaccountSDKType {
  owner: string;
  account_type: AccountTypeSDKType;
  subaccount_id?: SubaccountIdSDKType;
}
/** BusinessSubaccountNumberCursor records the next number to allocate. */

export interface BusinessSubaccountNumberCursor {
  owner: string;
  nextNumber: number;
}
/** BusinessSubaccountNumberCursor records the next number to allocate. */

export interface BusinessSubaccountNumberCursorSDKType {
  owner: string;
  next_number: number;
}
/** SpotOrderEpoch records the current signed-order version for a SPOT asset. */

export interface SpotOrderEpoch {
  subaccountId?: SubaccountId;
  assetId: number;
  epoch: Long;
}
/** SpotOrderEpoch records the current signed-order version for a SPOT asset. */

export interface SpotOrderEpochSDKType {
  subaccount_id?: SubaccountIdSDKType;
  asset_id: number;
  epoch: Long;
}

function createBaseGenesisState(): GenesisState {
  return {
    subaccounts: [],
    typedSubaccounts: [],
    businessNumberCursors: [],
    spotOrderEpochs: []
  };
}

export const GenesisState = {
  encode(message: GenesisState, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    for (const v of message.subaccounts) {
      Subaccount.encode(v!, writer.uint32(10).fork()).ldelim();
    }

    for (const v of message.typedSubaccounts) {
      TypedSubaccount.encode(v!, writer.uint32(18).fork()).ldelim();
    }

    for (const v of message.businessNumberCursors) {
      BusinessSubaccountNumberCursor.encode(v!, writer.uint32(26).fork()).ldelim();
    }

    for (const v of message.spotOrderEpochs) {
      SpotOrderEpoch.encode(v!, writer.uint32(34).fork()).ldelim();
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
          message.subaccounts.push(Subaccount.decode(reader, reader.uint32()));
          break;

        case 2:
          message.typedSubaccounts.push(TypedSubaccount.decode(reader, reader.uint32()));
          break;

        case 3:
          message.businessNumberCursors.push(BusinessSubaccountNumberCursor.decode(reader, reader.uint32()));
          break;

        case 4:
          message.spotOrderEpochs.push(SpotOrderEpoch.decode(reader, reader.uint32()));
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
    message.subaccounts = object.subaccounts?.map(e => Subaccount.fromPartial(e)) || [];
    message.typedSubaccounts = object.typedSubaccounts?.map(e => TypedSubaccount.fromPartial(e)) || [];
    message.businessNumberCursors = object.businessNumberCursors?.map(e => BusinessSubaccountNumberCursor.fromPartial(e)) || [];
    message.spotOrderEpochs = object.spotOrderEpochs?.map(e => SpotOrderEpoch.fromPartial(e)) || [];
    return message;
  }

};

function createBaseTypedSubaccount(): TypedSubaccount {
  return {
    owner: "",
    accountType: 0,
    subaccountId: undefined
  };
}

export const TypedSubaccount = {
  encode(message: TypedSubaccount, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.owner !== "") {
      writer.uint32(10).string(message.owner);
    }

    if (message.accountType !== 0) {
      writer.uint32(16).int32(message.accountType);
    }

    if (message.subaccountId !== undefined) {
      SubaccountId.encode(message.subaccountId, writer.uint32(26).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): TypedSubaccount {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseTypedSubaccount();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.owner = reader.string();
          break;

        case 2:
          message.accountType = (reader.int32() as any);
          break;

        case 3:
          message.subaccountId = SubaccountId.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<TypedSubaccount>): TypedSubaccount {
    const message = createBaseTypedSubaccount();
    message.owner = object.owner ?? "";
    message.accountType = object.accountType ?? 0;
    message.subaccountId = object.subaccountId !== undefined && object.subaccountId !== null ? SubaccountId.fromPartial(object.subaccountId) : undefined;
    return message;
  }

};

function createBaseBusinessSubaccountNumberCursor(): BusinessSubaccountNumberCursor {
  return {
    owner: "",
    nextNumber: 0
  };
}

export const BusinessSubaccountNumberCursor = {
  encode(message: BusinessSubaccountNumberCursor, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.owner !== "") {
      writer.uint32(10).string(message.owner);
    }

    if (message.nextNumber !== 0) {
      writer.uint32(16).uint32(message.nextNumber);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): BusinessSubaccountNumberCursor {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseBusinessSubaccountNumberCursor();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.owner = reader.string();
          break;

        case 2:
          message.nextNumber = reader.uint32();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<BusinessSubaccountNumberCursor>): BusinessSubaccountNumberCursor {
    const message = createBaseBusinessSubaccountNumberCursor();
    message.owner = object.owner ?? "";
    message.nextNumber = object.nextNumber ?? 0;
    return message;
  }

};

function createBaseSpotOrderEpoch(): SpotOrderEpoch {
  return {
    subaccountId: undefined,
    assetId: 0,
    epoch: Long.UZERO
  };
}

export const SpotOrderEpoch = {
  encode(message: SpotOrderEpoch, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.subaccountId !== undefined) {
      SubaccountId.encode(message.subaccountId, writer.uint32(10).fork()).ldelim();
    }

    if (message.assetId !== 0) {
      writer.uint32(16).uint32(message.assetId);
    }

    if (!message.epoch.isZero()) {
      writer.uint32(24).uint64(message.epoch);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): SpotOrderEpoch {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseSpotOrderEpoch();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.subaccountId = SubaccountId.decode(reader, reader.uint32());
          break;

        case 2:
          message.assetId = reader.uint32();
          break;

        case 3:
          message.epoch = (reader.uint64() as Long);
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<SpotOrderEpoch>): SpotOrderEpoch {
    const message = createBaseSpotOrderEpoch();
    message.subaccountId = object.subaccountId !== undefined && object.subaccountId !== null ? SubaccountId.fromPartial(object.subaccountId) : undefined;
    message.assetId = object.assetId ?? 0;
    message.epoch = object.epoch !== undefined && object.epoch !== null ? Long.fromValue(object.epoch) : Long.UZERO;
    return message;
  }

};