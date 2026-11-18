import { AccountType, AccountTypeSDKType, SubaccountId, SubaccountIdSDKType } from "./subaccount";
import * as _m0 from "protobufjs/minimal";
import { DeepPartial } from "../../helpers";
/**
 * MsgCreateSubaccount creates one explicitly typed business subaccount.
 * The chain allocates the subaccount number; callers must not provide one.
 */

export interface MsgCreateSubaccount {
  owner: string;
  accountType: AccountType;
}
/**
 * MsgCreateSubaccount creates one explicitly typed business subaccount.
 * The chain allocates the subaccount number; callers must not provide one.
 */

export interface MsgCreateSubaccountSDKType {
  owner: string;
  account_type: AccountTypeSDKType;
}
/** MsgCreateSubaccountResponse returns the identifier allocated by the chain. */

export interface MsgCreateSubaccountResponse {
  subaccountId?: SubaccountId;
}
/** MsgCreateSubaccountResponse returns the identifier allocated by the chain. */

export interface MsgCreateSubaccountResponseSDKType {
  subaccount_id?: SubaccountIdSDKType;
}

function createBaseMsgCreateSubaccount(): MsgCreateSubaccount {
  return {
    owner: "",
    accountType: 0
  };
}

export const MsgCreateSubaccount = {
  encode(message: MsgCreateSubaccount, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.owner !== "") {
      writer.uint32(10).string(message.owner);
    }

    if (message.accountType !== 0) {
      writer.uint32(16).int32(message.accountType);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgCreateSubaccount {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgCreateSubaccount();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.owner = reader.string();
          break;

        case 2:
          message.accountType = (reader.int32() as any);
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgCreateSubaccount>): MsgCreateSubaccount {
    const message = createBaseMsgCreateSubaccount();
    message.owner = object.owner ?? "";
    message.accountType = object.accountType ?? 0;
    return message;
  }

};

function createBaseMsgCreateSubaccountResponse(): MsgCreateSubaccountResponse {
  return {
    subaccountId: undefined
  };
}

export const MsgCreateSubaccountResponse = {
  encode(message: MsgCreateSubaccountResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.subaccountId !== undefined) {
      SubaccountId.encode(message.subaccountId, writer.uint32(10).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgCreateSubaccountResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgCreateSubaccountResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.subaccountId = SubaccountId.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgCreateSubaccountResponse>): MsgCreateSubaccountResponse {
    const message = createBaseMsgCreateSubaccountResponse();
    message.subaccountId = object.subaccountId !== undefined && object.subaccountId !== null ? SubaccountId.fromPartial(object.subaccountId) : undefined;
    return message;
  }

};