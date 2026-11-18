import * as _m0 from "protobufjs/minimal";
import { Long, DeepPartial } from "../../../../helpers";
/** BTCAddressEventV1 contains public committed event facts. */

export interface BTCAddressEventV1 {
  owner: string;
  network: string;
  genesisHash: string;
  rootId: string;
  /** Initial committee key epoch at address allocation; not a root generation counter. */

  initialKeyEpoch: Long;
  derivationPath: number[];
  script: Uint8Array;
  address: string;
  transition: string;
  scanStartHash: string;
  scanStartHeight: number;
}
/** BTCAddressEventV1 contains public committed event facts. */

export interface BTCAddressEventV1SDKType {
  owner: string;
  network: string;
  genesis_hash: string;
  root_id: string;
  /** Initial committee key epoch at address allocation; not a root generation counter. */

  initial_key_epoch: Long;
  derivation_path: number[];
  script: Uint8Array;
  address: string;
  transition: string;
  scan_start_hash: string;
  scan_start_height: number;
}
/** BTCDepositEventV1 contains public committed event facts. */

export interface BTCDepositEventV1 {
  genesisHash: string;
  txid: string;
  vout: number;
  recipient: string;
  amountSat: string;
  blockHash: string;
  blockHeight: number;
  txIndex: number;
  transition: string;
  reason: string;
  active: boolean;
  creditPresent: boolean;
  creditedAmountSat: string;
}
/** BTCDepositEventV1 contains public committed event facts. */

export interface BTCDepositEventV1SDKType {
  genesis_hash: string;
  txid: string;
  vout: number;
  recipient: string;
  amount_sat: string;
  block_hash: string;
  block_height: number;
  tx_index: number;
  transition: string;
  reason: string;
  active: boolean;
  credit_present: boolean;
  credited_amount_sat: string;
}
/** BTCWithdrawalEventV1 contains public committed event facts. */

export interface BTCWithdrawalEventV1 {
  requestId: string;
  planId: string;
  revision: Long;
  permitId: string;
  attempt: Long;
  owner: string;
  transition: string;
  reason: string;
  destinationAmountSat: string;
  feeSat: string;
  changeSat: string;
  txid: string;
  blockHash: string;
  includedOnly: boolean;
  displaced: boolean;
  burnDeltaSat: string;
}
/** BTCWithdrawalEventV1 contains public committed event facts. */

export interface BTCWithdrawalEventV1SDKType {
  request_id: string;
  plan_id: string;
  revision: Long;
  permit_id: string;
  attempt: Long;
  owner: string;
  transition: string;
  reason: string;
  destination_amount_sat: string;
  fee_sat: string;
  change_sat: string;
  txid: string;
  block_hash: string;
  included_only: boolean;
  displaced: boolean;
  burn_delta_sat: string;
}
/** BTCBridgeSummaryEventV1 contains public committed event facts. */

export interface BTCBridgeSummaryEventV1 {
  reserveSat: string;
  supplySat: string;
  unissuedSat: string;
  lockedSat: string;
  deficitSat: string;
  paused: boolean;
  pauseReason: string;
  reconciling: boolean;
}
/** BTCBridgeSummaryEventV1 contains public committed event facts. */

export interface BTCBridgeSummaryEventV1SDKType {
  reserve_sat: string;
  supply_sat: string;
  unissued_sat: string;
  locked_sat: string;
  deficit_sat: string;
  paused: boolean;
  pause_reason: string;
  reconciling: boolean;
}

function createBaseBTCAddressEventV1(): BTCAddressEventV1 {
  return {
    owner: "",
    network: "",
    genesisHash: "",
    rootId: "",
    initialKeyEpoch: Long.UZERO,
    derivationPath: [],
    script: new Uint8Array(),
    address: "",
    transition: "",
    scanStartHash: "",
    scanStartHeight: 0
  };
}

export const BTCAddressEventV1 = {
  encode(message: BTCAddressEventV1, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.owner !== "") {
      writer.uint32(10).string(message.owner);
    }

    if (message.network !== "") {
      writer.uint32(18).string(message.network);
    }

    if (message.genesisHash !== "") {
      writer.uint32(26).string(message.genesisHash);
    }

    if (message.rootId !== "") {
      writer.uint32(34).string(message.rootId);
    }

    if (!message.initialKeyEpoch.isZero()) {
      writer.uint32(40).uint64(message.initialKeyEpoch);
    }

    writer.uint32(50).fork();

    for (const v of message.derivationPath) {
      writer.uint32(v);
    }

    writer.ldelim();

    if (message.script.length !== 0) {
      writer.uint32(58).bytes(message.script);
    }

    if (message.address !== "") {
      writer.uint32(66).string(message.address);
    }

    if (message.transition !== "") {
      writer.uint32(74).string(message.transition);
    }

    if (message.scanStartHash !== "") {
      writer.uint32(82).string(message.scanStartHash);
    }

    if (message.scanStartHeight !== 0) {
      writer.uint32(88).uint32(message.scanStartHeight);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): BTCAddressEventV1 {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseBTCAddressEventV1();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.owner = reader.string();
          break;

        case 2:
          message.network = reader.string();
          break;

        case 3:
          message.genesisHash = reader.string();
          break;

        case 4:
          message.rootId = reader.string();
          break;

        case 5:
          message.initialKeyEpoch = (reader.uint64() as Long);
          break;

        case 6:
          if ((tag & 7) === 2) {
            const end2 = reader.uint32() + reader.pos;

            while (reader.pos < end2) {
              message.derivationPath.push(reader.uint32());
            }
          } else {
            message.derivationPath.push(reader.uint32());
          }

          break;

        case 7:
          message.script = reader.bytes();
          break;

        case 8:
          message.address = reader.string();
          break;

        case 9:
          message.transition = reader.string();
          break;

        case 10:
          message.scanStartHash = reader.string();
          break;

        case 11:
          message.scanStartHeight = reader.uint32();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<BTCAddressEventV1>): BTCAddressEventV1 {
    const message = createBaseBTCAddressEventV1();
    message.owner = object.owner ?? "";
    message.network = object.network ?? "";
    message.genesisHash = object.genesisHash ?? "";
    message.rootId = object.rootId ?? "";
    message.initialKeyEpoch = object.initialKeyEpoch !== undefined && object.initialKeyEpoch !== null ? Long.fromValue(object.initialKeyEpoch) : Long.UZERO;
    message.derivationPath = object.derivationPath?.map(e => e) || [];
    message.script = object.script ?? new Uint8Array();
    message.address = object.address ?? "";
    message.transition = object.transition ?? "";
    message.scanStartHash = object.scanStartHash ?? "";
    message.scanStartHeight = object.scanStartHeight ?? 0;
    return message;
  }

};

function createBaseBTCDepositEventV1(): BTCDepositEventV1 {
  return {
    genesisHash: "",
    txid: "",
    vout: 0,
    recipient: "",
    amountSat: "",
    blockHash: "",
    blockHeight: 0,
    txIndex: 0,
    transition: "",
    reason: "",
    active: false,
    creditPresent: false,
    creditedAmountSat: ""
  };
}

export const BTCDepositEventV1 = {
  encode(message: BTCDepositEventV1, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.genesisHash !== "") {
      writer.uint32(10).string(message.genesisHash);
    }

    if (message.txid !== "") {
      writer.uint32(18).string(message.txid);
    }

    if (message.vout !== 0) {
      writer.uint32(24).uint32(message.vout);
    }

    if (message.recipient !== "") {
      writer.uint32(34).string(message.recipient);
    }

    if (message.amountSat !== "") {
      writer.uint32(42).string(message.amountSat);
    }

    if (message.blockHash !== "") {
      writer.uint32(50).string(message.blockHash);
    }

    if (message.blockHeight !== 0) {
      writer.uint32(56).uint32(message.blockHeight);
    }

    if (message.txIndex !== 0) {
      writer.uint32(64).uint32(message.txIndex);
    }

    if (message.transition !== "") {
      writer.uint32(74).string(message.transition);
    }

    if (message.reason !== "") {
      writer.uint32(82).string(message.reason);
    }

    if (message.active === true) {
      writer.uint32(88).bool(message.active);
    }

    if (message.creditPresent === true) {
      writer.uint32(96).bool(message.creditPresent);
    }

    if (message.creditedAmountSat !== "") {
      writer.uint32(106).string(message.creditedAmountSat);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): BTCDepositEventV1 {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseBTCDepositEventV1();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.genesisHash = reader.string();
          break;

        case 2:
          message.txid = reader.string();
          break;

        case 3:
          message.vout = reader.uint32();
          break;

        case 4:
          message.recipient = reader.string();
          break;

        case 5:
          message.amountSat = reader.string();
          break;

        case 6:
          message.blockHash = reader.string();
          break;

        case 7:
          message.blockHeight = reader.uint32();
          break;

        case 8:
          message.txIndex = reader.uint32();
          break;

        case 9:
          message.transition = reader.string();
          break;

        case 10:
          message.reason = reader.string();
          break;

        case 11:
          message.active = reader.bool();
          break;

        case 12:
          message.creditPresent = reader.bool();
          break;

        case 13:
          message.creditedAmountSat = reader.string();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<BTCDepositEventV1>): BTCDepositEventV1 {
    const message = createBaseBTCDepositEventV1();
    message.genesisHash = object.genesisHash ?? "";
    message.txid = object.txid ?? "";
    message.vout = object.vout ?? 0;
    message.recipient = object.recipient ?? "";
    message.amountSat = object.amountSat ?? "";
    message.blockHash = object.blockHash ?? "";
    message.blockHeight = object.blockHeight ?? 0;
    message.txIndex = object.txIndex ?? 0;
    message.transition = object.transition ?? "";
    message.reason = object.reason ?? "";
    message.active = object.active ?? false;
    message.creditPresent = object.creditPresent ?? false;
    message.creditedAmountSat = object.creditedAmountSat ?? "";
    return message;
  }

};

function createBaseBTCWithdrawalEventV1(): BTCWithdrawalEventV1 {
  return {
    requestId: "",
    planId: "",
    revision: Long.UZERO,
    permitId: "",
    attempt: Long.UZERO,
    owner: "",
    transition: "",
    reason: "",
    destinationAmountSat: "",
    feeSat: "",
    changeSat: "",
    txid: "",
    blockHash: "",
    includedOnly: false,
    displaced: false,
    burnDeltaSat: ""
  };
}

export const BTCWithdrawalEventV1 = {
  encode(message: BTCWithdrawalEventV1, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.requestId !== "") {
      writer.uint32(10).string(message.requestId);
    }

    if (message.planId !== "") {
      writer.uint32(18).string(message.planId);
    }

    if (!message.revision.isZero()) {
      writer.uint32(24).uint64(message.revision);
    }

    if (message.permitId !== "") {
      writer.uint32(34).string(message.permitId);
    }

    if (!message.attempt.isZero()) {
      writer.uint32(40).uint64(message.attempt);
    }

    if (message.owner !== "") {
      writer.uint32(50).string(message.owner);
    }

    if (message.transition !== "") {
      writer.uint32(58).string(message.transition);
    }

    if (message.reason !== "") {
      writer.uint32(66).string(message.reason);
    }

    if (message.destinationAmountSat !== "") {
      writer.uint32(74).string(message.destinationAmountSat);
    }

    if (message.feeSat !== "") {
      writer.uint32(82).string(message.feeSat);
    }

    if (message.changeSat !== "") {
      writer.uint32(90).string(message.changeSat);
    }

    if (message.txid !== "") {
      writer.uint32(98).string(message.txid);
    }

    if (message.blockHash !== "") {
      writer.uint32(106).string(message.blockHash);
    }

    if (message.includedOnly === true) {
      writer.uint32(112).bool(message.includedOnly);
    }

    if (message.displaced === true) {
      writer.uint32(120).bool(message.displaced);
    }

    if (message.burnDeltaSat !== "") {
      writer.uint32(130).string(message.burnDeltaSat);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): BTCWithdrawalEventV1 {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseBTCWithdrawalEventV1();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.requestId = reader.string();
          break;

        case 2:
          message.planId = reader.string();
          break;

        case 3:
          message.revision = (reader.uint64() as Long);
          break;

        case 4:
          message.permitId = reader.string();
          break;

        case 5:
          message.attempt = (reader.uint64() as Long);
          break;

        case 6:
          message.owner = reader.string();
          break;

        case 7:
          message.transition = reader.string();
          break;

        case 8:
          message.reason = reader.string();
          break;

        case 9:
          message.destinationAmountSat = reader.string();
          break;

        case 10:
          message.feeSat = reader.string();
          break;

        case 11:
          message.changeSat = reader.string();
          break;

        case 12:
          message.txid = reader.string();
          break;

        case 13:
          message.blockHash = reader.string();
          break;

        case 14:
          message.includedOnly = reader.bool();
          break;

        case 15:
          message.displaced = reader.bool();
          break;

        case 16:
          message.burnDeltaSat = reader.string();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<BTCWithdrawalEventV1>): BTCWithdrawalEventV1 {
    const message = createBaseBTCWithdrawalEventV1();
    message.requestId = object.requestId ?? "";
    message.planId = object.planId ?? "";
    message.revision = object.revision !== undefined && object.revision !== null ? Long.fromValue(object.revision) : Long.UZERO;
    message.permitId = object.permitId ?? "";
    message.attempt = object.attempt !== undefined && object.attempt !== null ? Long.fromValue(object.attempt) : Long.UZERO;
    message.owner = object.owner ?? "";
    message.transition = object.transition ?? "";
    message.reason = object.reason ?? "";
    message.destinationAmountSat = object.destinationAmountSat ?? "";
    message.feeSat = object.feeSat ?? "";
    message.changeSat = object.changeSat ?? "";
    message.txid = object.txid ?? "";
    message.blockHash = object.blockHash ?? "";
    message.includedOnly = object.includedOnly ?? false;
    message.displaced = object.displaced ?? false;
    message.burnDeltaSat = object.burnDeltaSat ?? "";
    return message;
  }

};

function createBaseBTCBridgeSummaryEventV1(): BTCBridgeSummaryEventV1 {
  return {
    reserveSat: "",
    supplySat: "",
    unissuedSat: "",
    lockedSat: "",
    deficitSat: "",
    paused: false,
    pauseReason: "",
    reconciling: false
  };
}

export const BTCBridgeSummaryEventV1 = {
  encode(message: BTCBridgeSummaryEventV1, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.reserveSat !== "") {
      writer.uint32(10).string(message.reserveSat);
    }

    if (message.supplySat !== "") {
      writer.uint32(18).string(message.supplySat);
    }

    if (message.unissuedSat !== "") {
      writer.uint32(26).string(message.unissuedSat);
    }

    if (message.lockedSat !== "") {
      writer.uint32(34).string(message.lockedSat);
    }

    if (message.deficitSat !== "") {
      writer.uint32(42).string(message.deficitSat);
    }

    if (message.paused === true) {
      writer.uint32(48).bool(message.paused);
    }

    if (message.pauseReason !== "") {
      writer.uint32(58).string(message.pauseReason);
    }

    if (message.reconciling === true) {
      writer.uint32(64).bool(message.reconciling);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): BTCBridgeSummaryEventV1 {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseBTCBridgeSummaryEventV1();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.reserveSat = reader.string();
          break;

        case 2:
          message.supplySat = reader.string();
          break;

        case 3:
          message.unissuedSat = reader.string();
          break;

        case 4:
          message.lockedSat = reader.string();
          break;

        case 5:
          message.deficitSat = reader.string();
          break;

        case 6:
          message.paused = reader.bool();
          break;

        case 7:
          message.pauseReason = reader.string();
          break;

        case 8:
          message.reconciling = reader.bool();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<BTCBridgeSummaryEventV1>): BTCBridgeSummaryEventV1 {
    const message = createBaseBTCBridgeSummaryEventV1();
    message.reserveSat = object.reserveSat ?? "";
    message.supplySat = object.supplySat ?? "";
    message.unissuedSat = object.unissuedSat ?? "";
    message.lockedSat = object.lockedSat ?? "";
    message.deficitSat = object.deficitSat ?? "";
    message.paused = object.paused ?? false;
    message.pauseReason = object.pauseReason ?? "";
    message.reconciling = object.reconciling ?? false;
    return message;
  }

};