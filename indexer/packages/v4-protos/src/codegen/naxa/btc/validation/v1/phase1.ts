import * as _m0 from "protobufjs/minimal";
import { DeepPartial, Long } from "../../../../helpers";
/** Frozen D10 payload encoding shared by on-chain and observer validation. */

export interface Position {
  height: number;
  hash: Uint8Array;
}
/** Frozen D10 payload encoding shared by on-chain and observer validation. */

export interface PositionSDKType {
  height: number;
  hash: Uint8Array;
}
export interface ScopePayload {
  naxaChainId: string;
  bitcoinGenesis: Uint8Array;
  headerBase?: Position;
  scanAnchor?: Position;
  controlScriptDigest: Uint8Array;
  registryVersion: Long;
  ruleVersion: Long;
  observerEpoch: Long;
  block?: Position;
  parentHash: Uint8Array;
  previousScopeId: Uint8Array;
}
export interface ScopePayloadSDKType {
  naxa_chain_id: string;
  bitcoin_genesis: Uint8Array;
  header_base?: PositionSDKType;
  scan_anchor?: PositionSDKType;
  control_script_digest: Uint8Array;
  registry_version: Long;
  rule_version: Long;
  observer_epoch: Long;
  block?: PositionSDKType;
  parent_hash: Uint8Array;
  previous_scope_id: Uint8Array;
}
export interface EvidenceRef {
  blockHash: Uint8Array;
  txIndex: number;
  txid: Uint8Array;
}
export interface EvidenceRefSDKType {
  block_hash: Uint8Array;
  tx_index: number;
  txid: Uint8Array;
}
export interface ObservedEvent {
  evidence?: EvidenceRef;
  kind: number;
  ioIndex: number;
}
export interface ObservedEventSDKType {
  evidence?: EvidenceRefSDKType;
  kind: number;
  io_index: number;
}
export interface ManifestPayload {
  scopeId: Uint8Array;
  events: ObservedEvent[];
}
export interface ManifestPayloadSDKType {
  scope_id: Uint8Array;
  events: ObservedEventSDKType[];
}
export interface ScriptSetPayload {
  bitcoinGenesis: Uint8Array;
  version: Long;
  scripts: Uint8Array[];
}
export interface ScriptSetPayloadSDKType {
  bitcoin_genesis: Uint8Array;
  version: Long;
  scripts: Uint8Array[];
}

function createBasePosition(): Position {
  return {
    height: 0,
    hash: new Uint8Array()
  };
}

export const Position = {
  encode(message: Position, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.height !== 0) {
      writer.uint32(8).uint32(message.height);
    }

    if (message.hash.length !== 0) {
      writer.uint32(18).bytes(message.hash);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): Position {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBasePosition();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.height = reader.uint32();
          break;

        case 2:
          message.hash = reader.bytes();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<Position>): Position {
    const message = createBasePosition();
    message.height = object.height ?? 0;
    message.hash = object.hash ?? new Uint8Array();
    return message;
  }

};

function createBaseScopePayload(): ScopePayload {
  return {
    naxaChainId: "",
    bitcoinGenesis: new Uint8Array(),
    headerBase: undefined,
    scanAnchor: undefined,
    controlScriptDigest: new Uint8Array(),
    registryVersion: Long.UZERO,
    ruleVersion: Long.UZERO,
    observerEpoch: Long.UZERO,
    block: undefined,
    parentHash: new Uint8Array(),
    previousScopeId: new Uint8Array()
  };
}

export const ScopePayload = {
  encode(message: ScopePayload, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.naxaChainId !== "") {
      writer.uint32(10).string(message.naxaChainId);
    }

    if (message.bitcoinGenesis.length !== 0) {
      writer.uint32(18).bytes(message.bitcoinGenesis);
    }

    if (message.headerBase !== undefined) {
      Position.encode(message.headerBase, writer.uint32(26).fork()).ldelim();
    }

    if (message.scanAnchor !== undefined) {
      Position.encode(message.scanAnchor, writer.uint32(34).fork()).ldelim();
    }

    if (message.controlScriptDigest.length !== 0) {
      writer.uint32(42).bytes(message.controlScriptDigest);
    }

    if (!message.registryVersion.isZero()) {
      writer.uint32(48).uint64(message.registryVersion);
    }

    if (!message.ruleVersion.isZero()) {
      writer.uint32(56).uint64(message.ruleVersion);
    }

    if (!message.observerEpoch.isZero()) {
      writer.uint32(64).uint64(message.observerEpoch);
    }

    if (message.block !== undefined) {
      Position.encode(message.block, writer.uint32(74).fork()).ldelim();
    }

    if (message.parentHash.length !== 0) {
      writer.uint32(82).bytes(message.parentHash);
    }

    if (message.previousScopeId.length !== 0) {
      writer.uint32(90).bytes(message.previousScopeId);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): ScopePayload {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseScopePayload();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.naxaChainId = reader.string();
          break;

        case 2:
          message.bitcoinGenesis = reader.bytes();
          break;

        case 3:
          message.headerBase = Position.decode(reader, reader.uint32());
          break;

        case 4:
          message.scanAnchor = Position.decode(reader, reader.uint32());
          break;

        case 5:
          message.controlScriptDigest = reader.bytes();
          break;

        case 6:
          message.registryVersion = (reader.uint64() as Long);
          break;

        case 7:
          message.ruleVersion = (reader.uint64() as Long);
          break;

        case 8:
          message.observerEpoch = (reader.uint64() as Long);
          break;

        case 9:
          message.block = Position.decode(reader, reader.uint32());
          break;

        case 10:
          message.parentHash = reader.bytes();
          break;

        case 11:
          message.previousScopeId = reader.bytes();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<ScopePayload>): ScopePayload {
    const message = createBaseScopePayload();
    message.naxaChainId = object.naxaChainId ?? "";
    message.bitcoinGenesis = object.bitcoinGenesis ?? new Uint8Array();
    message.headerBase = object.headerBase !== undefined && object.headerBase !== null ? Position.fromPartial(object.headerBase) : undefined;
    message.scanAnchor = object.scanAnchor !== undefined && object.scanAnchor !== null ? Position.fromPartial(object.scanAnchor) : undefined;
    message.controlScriptDigest = object.controlScriptDigest ?? new Uint8Array();
    message.registryVersion = object.registryVersion !== undefined && object.registryVersion !== null ? Long.fromValue(object.registryVersion) : Long.UZERO;
    message.ruleVersion = object.ruleVersion !== undefined && object.ruleVersion !== null ? Long.fromValue(object.ruleVersion) : Long.UZERO;
    message.observerEpoch = object.observerEpoch !== undefined && object.observerEpoch !== null ? Long.fromValue(object.observerEpoch) : Long.UZERO;
    message.block = object.block !== undefined && object.block !== null ? Position.fromPartial(object.block) : undefined;
    message.parentHash = object.parentHash ?? new Uint8Array();
    message.previousScopeId = object.previousScopeId ?? new Uint8Array();
    return message;
  }

};

function createBaseEvidenceRef(): EvidenceRef {
  return {
    blockHash: new Uint8Array(),
    txIndex: 0,
    txid: new Uint8Array()
  };
}

export const EvidenceRef = {
  encode(message: EvidenceRef, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.blockHash.length !== 0) {
      writer.uint32(10).bytes(message.blockHash);
    }

    if (message.txIndex !== 0) {
      writer.uint32(16).uint32(message.txIndex);
    }

    if (message.txid.length !== 0) {
      writer.uint32(26).bytes(message.txid);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): EvidenceRef {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseEvidenceRef();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.blockHash = reader.bytes();
          break;

        case 2:
          message.txIndex = reader.uint32();
          break;

        case 3:
          message.txid = reader.bytes();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<EvidenceRef>): EvidenceRef {
    const message = createBaseEvidenceRef();
    message.blockHash = object.blockHash ?? new Uint8Array();
    message.txIndex = object.txIndex ?? 0;
    message.txid = object.txid ?? new Uint8Array();
    return message;
  }

};

function createBaseObservedEvent(): ObservedEvent {
  return {
    evidence: undefined,
    kind: 0,
    ioIndex: 0
  };
}

export const ObservedEvent = {
  encode(message: ObservedEvent, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.evidence !== undefined) {
      EvidenceRef.encode(message.evidence, writer.uint32(10).fork()).ldelim();
    }

    if (message.kind !== 0) {
      writer.uint32(16).uint32(message.kind);
    }

    if (message.ioIndex !== 0) {
      writer.uint32(24).uint32(message.ioIndex);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): ObservedEvent {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseObservedEvent();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.evidence = EvidenceRef.decode(reader, reader.uint32());
          break;

        case 2:
          message.kind = reader.uint32();
          break;

        case 3:
          message.ioIndex = reader.uint32();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<ObservedEvent>): ObservedEvent {
    const message = createBaseObservedEvent();
    message.evidence = object.evidence !== undefined && object.evidence !== null ? EvidenceRef.fromPartial(object.evidence) : undefined;
    message.kind = object.kind ?? 0;
    message.ioIndex = object.ioIndex ?? 0;
    return message;
  }

};

function createBaseManifestPayload(): ManifestPayload {
  return {
    scopeId: new Uint8Array(),
    events: []
  };
}

export const ManifestPayload = {
  encode(message: ManifestPayload, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.scopeId.length !== 0) {
      writer.uint32(10).bytes(message.scopeId);
    }

    for (const v of message.events) {
      ObservedEvent.encode(v!, writer.uint32(18).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): ManifestPayload {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseManifestPayload();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.scopeId = reader.bytes();
          break;

        case 2:
          message.events.push(ObservedEvent.decode(reader, reader.uint32()));
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<ManifestPayload>): ManifestPayload {
    const message = createBaseManifestPayload();
    message.scopeId = object.scopeId ?? new Uint8Array();
    message.events = object.events?.map(e => ObservedEvent.fromPartial(e)) || [];
    return message;
  }

};

function createBaseScriptSetPayload(): ScriptSetPayload {
  return {
    bitcoinGenesis: new Uint8Array(),
    version: Long.UZERO,
    scripts: []
  };
}

export const ScriptSetPayload = {
  encode(message: ScriptSetPayload, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.bitcoinGenesis.length !== 0) {
      writer.uint32(10).bytes(message.bitcoinGenesis);
    }

    if (!message.version.isZero()) {
      writer.uint32(16).uint64(message.version);
    }

    for (const v of message.scripts) {
      writer.uint32(26).bytes(v!);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): ScriptSetPayload {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseScriptSetPayload();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.bitcoinGenesis = reader.bytes();
          break;

        case 2:
          message.version = (reader.uint64() as Long);
          break;

        case 3:
          message.scripts.push(reader.bytes());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<ScriptSetPayload>): ScriptSetPayload {
    const message = createBaseScriptSetPayload();
    message.bitcoinGenesis = object.bitcoinGenesis ?? new Uint8Array();
    message.version = object.version !== undefined && object.version !== null ? Long.fromValue(object.version) : Long.UZERO;
    message.scripts = object.scripts?.map(e => e) || [];
    return message;
  }

};