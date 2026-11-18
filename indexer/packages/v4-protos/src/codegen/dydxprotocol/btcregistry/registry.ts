import * as _m0 from "protobufjs/minimal";
import { Long, DeepPartial } from "../../helpers";
/** Shared public registry wire data; no SDK messages or private key material. */

export interface RegistryHeaderV2 {
  /** Shared public registry wire data; no SDK messages or private key material. */
  hash: Uint8Array;
  /** Shared public registry wire data; no SDK messages or private key material. */

  height: number;
  /** Shared public registry wire data; no SDK messages or private key material. */

  revision: Long;
  /** Shared public registry wire data; no SDK messages or private key material. */

  lastProgress: Long;
}
/** Shared public registry wire data; no SDK messages or private key material. */

export interface RegistryHeaderV2SDKType {
  /** Shared public registry wire data; no SDK messages or private key material. */
  hash: Uint8Array;
  /** Shared public registry wire data; no SDK messages or private key material. */

  height: number;
  /** Shared public registry wire data; no SDK messages or private key material. */

  revision: Long;
  /** Shared public registry wire data; no SDK messages or private key material. */

  last_progress: Long;
}
export interface LegacyApprovedAddressV2 {
  recipient: string;
  script: Uint8Array;
  custodyKeyId: string;
  derivationReference: string;
  generationReference: string;
  keyEpoch: Long;
  ruleVersion: number;
}
export interface LegacyApprovedAddressV2SDKType {
  recipient: string;
  script: Uint8Array;
  custody_key_id: string;
  derivation_reference: string;
  generation_reference: string;
  key_epoch: Long;
  rule_version: number;
}
export interface RegistryStateManifestV2 {
  format: number;
  naxaChainId: string;
  network: string;
  bitcoinGenesis: Uint8Array;
  rootBindingDigest: Uint8Array;
  policyVersion: Long;
  revision: Long;
  controlCount: Long;
  registrationCount: Long;
  eventDigest: Uint8Array;
  controlDigest: Uint8Array;
  safetyStateVersion: Long;
  paused: boolean;
  legacyIdReserve: Long;
  legacyEntries: Long;
  legacyControls: Long;
  legacyRegistrations: Long;
  legacyDigest: Uint8Array;
  walletId: Uint8Array;
  generationRule: number;
}
export interface RegistryStateManifestV2SDKType {
  format: number;
  naxa_chain_id: string;
  network: string;
  bitcoin_genesis: Uint8Array;
  root_binding_digest: Uint8Array;
  policy_version: Long;
  revision: Long;
  control_count: Long;
  registration_count: Long;
  event_digest: Uint8Array;
  control_digest: Uint8Array;
  safety_state_version: Long;
  paused: boolean;
  legacy_id_reserve: Long;
  legacy_entries: Long;
  legacy_controls: Long;
  legacy_registrations: Long;
  legacy_digest: Uint8Array;
  wallet_id: Uint8Array;
  generation_rule: number;
}
/** This is an explicit v2 reference, never D10's frozen ScopePayload. */

export interface RegistrySnapshotRefV2 {
  state?: RegistryStateManifestV2;
  naxaHeight: Long;
  naxaBlockId: Uint8Array;
  scanAnchor?: RegistryHeaderV2;
  acceptedTip?: RegistryHeaderV2;
  digestAlgorithm: string;
  snapshotDigest: Uint8Array;
  headReady: boolean;
}
/** This is an explicit v2 reference, never D10's frozen ScopePayload. */

export interface RegistrySnapshotRefV2SDKType {
  state?: RegistryStateManifestV2SDKType;
  naxa_height: Long;
  naxa_block_id: Uint8Array;
  scan_anchor?: RegistryHeaderV2SDKType;
  accepted_tip?: RegistryHeaderV2SDKType;
  digest_algorithm: string;
  snapshot_digest: Uint8Array;
  head_ready: boolean;
}
export interface RegistryBlockV2 {
  height: Long;
  hash: Uint8Array;
}
export interface RegistryBlockV2SDKType {
  height: Long;
  hash: Uint8Array;
}
export interface RegistryRegistrationV2 {
  id: Long;
  scanStartBlock?: RegistryHeaderV2;
  registeredAt?: RegistryBlockV2;
}
export interface RegistryRegistrationV2SDKType {
  id: Long;
  scan_start_block?: RegistryHeaderV2SDKType;
  registered_at?: RegistryBlockV2SDKType;
}
export interface RegistryDerivedBindingV2 {
  format: number;
  naxaChainId: string;
  network: string;
  bitcoinGenesis: Uint8Array;
  recipient: Uint8Array;
  requestId: Long;
  allocationIndex: Long;
  path: number[];
  walletId: Uint8Array;
  rootId: Uint8Array;
  rootBindingDigest: Uint8Array;
  generationRule: number;
  initialKeyEpoch: Long;
  script: Uint8Array;
  requestedAt?: RegistryBlockV2;
  registration?: RegistryRegistrationV2;
}
export interface RegistryDerivedBindingV2SDKType {
  format: number;
  naxa_chain_id: string;
  network: string;
  bitcoin_genesis: Uint8Array;
  recipient: Uint8Array;
  request_id: Long;
  allocation_index: Long;
  path: number[];
  wallet_id: Uint8Array;
  root_id: Uint8Array;
  root_binding_digest: Uint8Array;
  generation_rule: number;
  initial_key_epoch: Long;
  script: Uint8Array;
  requested_at?: RegistryBlockV2SDKType;
  registration?: RegistryRegistrationV2SDKType;
}
export interface RegistryLegacyBindingV2 {
  owner: Uint8Array;
  requestId: Long;
  entry?: LegacyApprovedAddressV2;
  requestedAt?: RegistryBlockV2;
  registration?: RegistryRegistrationV2;
}
export interface RegistryLegacyBindingV2SDKType {
  owner: Uint8Array;
  request_id: Long;
  entry?: LegacyApprovedAddressV2SDKType;
  requested_at?: RegistryBlockV2SDKType;
  registration?: RegistryRegistrationV2SDKType;
}
export interface PublicRegistryRevisionV2 {
  revision: Long;
  kind: number;
  script: Uint8Array;
  controlId: Long;
  provenanceKind: number;
  rootBindingDigest: Uint8Array;
  binding?: RegistryDerivedBindingV2;
  legacy?: RegistryLegacyBindingV2;
  eventDigest: Uint8Array;
  controlDigest: Uint8Array;
  controlCount: Long;
  registrationCount: Long;
}
export interface PublicRegistryRevisionV2SDKType {
  revision: Long;
  kind: number;
  script: Uint8Array;
  control_id: Long;
  provenance_kind: number;
  root_binding_digest: Uint8Array;
  binding?: RegistryDerivedBindingV2SDKType;
  legacy?: RegistryLegacyBindingV2SDKType;
  event_digest: Uint8Array;
  control_digest: Uint8Array;
  control_count: Long;
  registration_count: Long;
}

function createBaseRegistryHeaderV2(): RegistryHeaderV2 {
  return {
    hash: new Uint8Array(),
    height: 0,
    revision: Long.UZERO,
    lastProgress: Long.ZERO
  };
}

export const RegistryHeaderV2 = {
  encode(message: RegistryHeaderV2, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.hash.length !== 0) {
      writer.uint32(10).bytes(message.hash);
    }

    if (message.height !== 0) {
      writer.uint32(16).uint32(message.height);
    }

    if (!message.revision.isZero()) {
      writer.uint32(24).uint64(message.revision);
    }

    if (!message.lastProgress.isZero()) {
      writer.uint32(32).int64(message.lastProgress);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): RegistryHeaderV2 {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseRegistryHeaderV2();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.hash = reader.bytes();
          break;

        case 2:
          message.height = reader.uint32();
          break;

        case 3:
          message.revision = (reader.uint64() as Long);
          break;

        case 4:
          message.lastProgress = (reader.int64() as Long);
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<RegistryHeaderV2>): RegistryHeaderV2 {
    const message = createBaseRegistryHeaderV2();
    message.hash = object.hash ?? new Uint8Array();
    message.height = object.height ?? 0;
    message.revision = object.revision !== undefined && object.revision !== null ? Long.fromValue(object.revision) : Long.UZERO;
    message.lastProgress = object.lastProgress !== undefined && object.lastProgress !== null ? Long.fromValue(object.lastProgress) : Long.ZERO;
    return message;
  }

};

function createBaseLegacyApprovedAddressV2(): LegacyApprovedAddressV2 {
  return {
    recipient: "",
    script: new Uint8Array(),
    custodyKeyId: "",
    derivationReference: "",
    generationReference: "",
    keyEpoch: Long.UZERO,
    ruleVersion: 0
  };
}

export const LegacyApprovedAddressV2 = {
  encode(message: LegacyApprovedAddressV2, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.recipient !== "") {
      writer.uint32(10).string(message.recipient);
    }

    if (message.script.length !== 0) {
      writer.uint32(18).bytes(message.script);
    }

    if (message.custodyKeyId !== "") {
      writer.uint32(26).string(message.custodyKeyId);
    }

    if (message.derivationReference !== "") {
      writer.uint32(34).string(message.derivationReference);
    }

    if (message.generationReference !== "") {
      writer.uint32(42).string(message.generationReference);
    }

    if (!message.keyEpoch.isZero()) {
      writer.uint32(48).uint64(message.keyEpoch);
    }

    if (message.ruleVersion !== 0) {
      writer.uint32(56).uint32(message.ruleVersion);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): LegacyApprovedAddressV2 {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseLegacyApprovedAddressV2();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.recipient = reader.string();
          break;

        case 2:
          message.script = reader.bytes();
          break;

        case 3:
          message.custodyKeyId = reader.string();
          break;

        case 4:
          message.derivationReference = reader.string();
          break;

        case 5:
          message.generationReference = reader.string();
          break;

        case 6:
          message.keyEpoch = (reader.uint64() as Long);
          break;

        case 7:
          message.ruleVersion = reader.uint32();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<LegacyApprovedAddressV2>): LegacyApprovedAddressV2 {
    const message = createBaseLegacyApprovedAddressV2();
    message.recipient = object.recipient ?? "";
    message.script = object.script ?? new Uint8Array();
    message.custodyKeyId = object.custodyKeyId ?? "";
    message.derivationReference = object.derivationReference ?? "";
    message.generationReference = object.generationReference ?? "";
    message.keyEpoch = object.keyEpoch !== undefined && object.keyEpoch !== null ? Long.fromValue(object.keyEpoch) : Long.UZERO;
    message.ruleVersion = object.ruleVersion ?? 0;
    return message;
  }

};

function createBaseRegistryStateManifestV2(): RegistryStateManifestV2 {
  return {
    format: 0,
    naxaChainId: "",
    network: "",
    bitcoinGenesis: new Uint8Array(),
    rootBindingDigest: new Uint8Array(),
    policyVersion: Long.UZERO,
    revision: Long.UZERO,
    controlCount: Long.UZERO,
    registrationCount: Long.UZERO,
    eventDigest: new Uint8Array(),
    controlDigest: new Uint8Array(),
    safetyStateVersion: Long.UZERO,
    paused: false,
    legacyIdReserve: Long.UZERO,
    legacyEntries: Long.UZERO,
    legacyControls: Long.UZERO,
    legacyRegistrations: Long.UZERO,
    legacyDigest: new Uint8Array(),
    walletId: new Uint8Array(),
    generationRule: 0
  };
}

export const RegistryStateManifestV2 = {
  encode(message: RegistryStateManifestV2, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.format !== 0) {
      writer.uint32(8).uint32(message.format);
    }

    if (message.naxaChainId !== "") {
      writer.uint32(18).string(message.naxaChainId);
    }

    if (message.network !== "") {
      writer.uint32(26).string(message.network);
    }

    if (message.bitcoinGenesis.length !== 0) {
      writer.uint32(34).bytes(message.bitcoinGenesis);
    }

    if (message.rootBindingDigest.length !== 0) {
      writer.uint32(42).bytes(message.rootBindingDigest);
    }

    if (!message.policyVersion.isZero()) {
      writer.uint32(48).uint64(message.policyVersion);
    }

    if (!message.revision.isZero()) {
      writer.uint32(56).uint64(message.revision);
    }

    if (!message.controlCount.isZero()) {
      writer.uint32(64).uint64(message.controlCount);
    }

    if (!message.registrationCount.isZero()) {
      writer.uint32(72).uint64(message.registrationCount);
    }

    if (message.eventDigest.length !== 0) {
      writer.uint32(82).bytes(message.eventDigest);
    }

    if (message.controlDigest.length !== 0) {
      writer.uint32(90).bytes(message.controlDigest);
    }

    if (!message.safetyStateVersion.isZero()) {
      writer.uint32(96).uint64(message.safetyStateVersion);
    }

    if (message.paused === true) {
      writer.uint32(104).bool(message.paused);
    }

    if (!message.legacyIdReserve.isZero()) {
      writer.uint32(112).uint64(message.legacyIdReserve);
    }

    if (!message.legacyEntries.isZero()) {
      writer.uint32(120).uint64(message.legacyEntries);
    }

    if (!message.legacyControls.isZero()) {
      writer.uint32(128).uint64(message.legacyControls);
    }

    if (!message.legacyRegistrations.isZero()) {
      writer.uint32(136).uint64(message.legacyRegistrations);
    }

    if (message.legacyDigest.length !== 0) {
      writer.uint32(146).bytes(message.legacyDigest);
    }

    if (message.walletId.length !== 0) {
      writer.uint32(154).bytes(message.walletId);
    }

    if (message.generationRule !== 0) {
      writer.uint32(160).uint32(message.generationRule);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): RegistryStateManifestV2 {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseRegistryStateManifestV2();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.format = reader.uint32();
          break;

        case 2:
          message.naxaChainId = reader.string();
          break;

        case 3:
          message.network = reader.string();
          break;

        case 4:
          message.bitcoinGenesis = reader.bytes();
          break;

        case 5:
          message.rootBindingDigest = reader.bytes();
          break;

        case 6:
          message.policyVersion = (reader.uint64() as Long);
          break;

        case 7:
          message.revision = (reader.uint64() as Long);
          break;

        case 8:
          message.controlCount = (reader.uint64() as Long);
          break;

        case 9:
          message.registrationCount = (reader.uint64() as Long);
          break;

        case 10:
          message.eventDigest = reader.bytes();
          break;

        case 11:
          message.controlDigest = reader.bytes();
          break;

        case 12:
          message.safetyStateVersion = (reader.uint64() as Long);
          break;

        case 13:
          message.paused = reader.bool();
          break;

        case 14:
          message.legacyIdReserve = (reader.uint64() as Long);
          break;

        case 15:
          message.legacyEntries = (reader.uint64() as Long);
          break;

        case 16:
          message.legacyControls = (reader.uint64() as Long);
          break;

        case 17:
          message.legacyRegistrations = (reader.uint64() as Long);
          break;

        case 18:
          message.legacyDigest = reader.bytes();
          break;

        case 19:
          message.walletId = reader.bytes();
          break;

        case 20:
          message.generationRule = reader.uint32();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<RegistryStateManifestV2>): RegistryStateManifestV2 {
    const message = createBaseRegistryStateManifestV2();
    message.format = object.format ?? 0;
    message.naxaChainId = object.naxaChainId ?? "";
    message.network = object.network ?? "";
    message.bitcoinGenesis = object.bitcoinGenesis ?? new Uint8Array();
    message.rootBindingDigest = object.rootBindingDigest ?? new Uint8Array();
    message.policyVersion = object.policyVersion !== undefined && object.policyVersion !== null ? Long.fromValue(object.policyVersion) : Long.UZERO;
    message.revision = object.revision !== undefined && object.revision !== null ? Long.fromValue(object.revision) : Long.UZERO;
    message.controlCount = object.controlCount !== undefined && object.controlCount !== null ? Long.fromValue(object.controlCount) : Long.UZERO;
    message.registrationCount = object.registrationCount !== undefined && object.registrationCount !== null ? Long.fromValue(object.registrationCount) : Long.UZERO;
    message.eventDigest = object.eventDigest ?? new Uint8Array();
    message.controlDigest = object.controlDigest ?? new Uint8Array();
    message.safetyStateVersion = object.safetyStateVersion !== undefined && object.safetyStateVersion !== null ? Long.fromValue(object.safetyStateVersion) : Long.UZERO;
    message.paused = object.paused ?? false;
    message.legacyIdReserve = object.legacyIdReserve !== undefined && object.legacyIdReserve !== null ? Long.fromValue(object.legacyIdReserve) : Long.UZERO;
    message.legacyEntries = object.legacyEntries !== undefined && object.legacyEntries !== null ? Long.fromValue(object.legacyEntries) : Long.UZERO;
    message.legacyControls = object.legacyControls !== undefined && object.legacyControls !== null ? Long.fromValue(object.legacyControls) : Long.UZERO;
    message.legacyRegistrations = object.legacyRegistrations !== undefined && object.legacyRegistrations !== null ? Long.fromValue(object.legacyRegistrations) : Long.UZERO;
    message.legacyDigest = object.legacyDigest ?? new Uint8Array();
    message.walletId = object.walletId ?? new Uint8Array();
    message.generationRule = object.generationRule ?? 0;
    return message;
  }

};

function createBaseRegistrySnapshotRefV2(): RegistrySnapshotRefV2 {
  return {
    state: undefined,
    naxaHeight: Long.UZERO,
    naxaBlockId: new Uint8Array(),
    scanAnchor: undefined,
    acceptedTip: undefined,
    digestAlgorithm: "",
    snapshotDigest: new Uint8Array(),
    headReady: false
  };
}

export const RegistrySnapshotRefV2 = {
  encode(message: RegistrySnapshotRefV2, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.state !== undefined) {
      RegistryStateManifestV2.encode(message.state, writer.uint32(10).fork()).ldelim();
    }

    if (!message.naxaHeight.isZero()) {
      writer.uint32(16).uint64(message.naxaHeight);
    }

    if (message.naxaBlockId.length !== 0) {
      writer.uint32(26).bytes(message.naxaBlockId);
    }

    if (message.scanAnchor !== undefined) {
      RegistryHeaderV2.encode(message.scanAnchor, writer.uint32(34).fork()).ldelim();
    }

    if (message.acceptedTip !== undefined) {
      RegistryHeaderV2.encode(message.acceptedTip, writer.uint32(42).fork()).ldelim();
    }

    if (message.digestAlgorithm !== "") {
      writer.uint32(50).string(message.digestAlgorithm);
    }

    if (message.snapshotDigest.length !== 0) {
      writer.uint32(58).bytes(message.snapshotDigest);
    }

    if (message.headReady === true) {
      writer.uint32(64).bool(message.headReady);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): RegistrySnapshotRefV2 {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseRegistrySnapshotRefV2();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.state = RegistryStateManifestV2.decode(reader, reader.uint32());
          break;

        case 2:
          message.naxaHeight = (reader.uint64() as Long);
          break;

        case 3:
          message.naxaBlockId = reader.bytes();
          break;

        case 4:
          message.scanAnchor = RegistryHeaderV2.decode(reader, reader.uint32());
          break;

        case 5:
          message.acceptedTip = RegistryHeaderV2.decode(reader, reader.uint32());
          break;

        case 6:
          message.digestAlgorithm = reader.string();
          break;

        case 7:
          message.snapshotDigest = reader.bytes();
          break;

        case 8:
          message.headReady = reader.bool();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<RegistrySnapshotRefV2>): RegistrySnapshotRefV2 {
    const message = createBaseRegistrySnapshotRefV2();
    message.state = object.state !== undefined && object.state !== null ? RegistryStateManifestV2.fromPartial(object.state) : undefined;
    message.naxaHeight = object.naxaHeight !== undefined && object.naxaHeight !== null ? Long.fromValue(object.naxaHeight) : Long.UZERO;
    message.naxaBlockId = object.naxaBlockId ?? new Uint8Array();
    message.scanAnchor = object.scanAnchor !== undefined && object.scanAnchor !== null ? RegistryHeaderV2.fromPartial(object.scanAnchor) : undefined;
    message.acceptedTip = object.acceptedTip !== undefined && object.acceptedTip !== null ? RegistryHeaderV2.fromPartial(object.acceptedTip) : undefined;
    message.digestAlgorithm = object.digestAlgorithm ?? "";
    message.snapshotDigest = object.snapshotDigest ?? new Uint8Array();
    message.headReady = object.headReady ?? false;
    return message;
  }

};

function createBaseRegistryBlockV2(): RegistryBlockV2 {
  return {
    height: Long.UZERO,
    hash: new Uint8Array()
  };
}

export const RegistryBlockV2 = {
  encode(message: RegistryBlockV2, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (!message.height.isZero()) {
      writer.uint32(8).uint64(message.height);
    }

    if (message.hash.length !== 0) {
      writer.uint32(18).bytes(message.hash);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): RegistryBlockV2 {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseRegistryBlockV2();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.height = (reader.uint64() as Long);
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

  fromPartial(object: DeepPartial<RegistryBlockV2>): RegistryBlockV2 {
    const message = createBaseRegistryBlockV2();
    message.height = object.height !== undefined && object.height !== null ? Long.fromValue(object.height) : Long.UZERO;
    message.hash = object.hash ?? new Uint8Array();
    return message;
  }

};

function createBaseRegistryRegistrationV2(): RegistryRegistrationV2 {
  return {
    id: Long.UZERO,
    scanStartBlock: undefined,
    registeredAt: undefined
  };
}

export const RegistryRegistrationV2 = {
  encode(message: RegistryRegistrationV2, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (!message.id.isZero()) {
      writer.uint32(8).uint64(message.id);
    }

    if (message.scanStartBlock !== undefined) {
      RegistryHeaderV2.encode(message.scanStartBlock, writer.uint32(42).fork()).ldelim();
    }

    if (message.registeredAt !== undefined) {
      RegistryBlockV2.encode(message.registeredAt, writer.uint32(26).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): RegistryRegistrationV2 {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseRegistryRegistrationV2();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.id = (reader.uint64() as Long);
          break;

        case 5:
          message.scanStartBlock = RegistryHeaderV2.decode(reader, reader.uint32());
          break;

        case 3:
          message.registeredAt = RegistryBlockV2.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<RegistryRegistrationV2>): RegistryRegistrationV2 {
    const message = createBaseRegistryRegistrationV2();
    message.id = object.id !== undefined && object.id !== null ? Long.fromValue(object.id) : Long.UZERO;
    message.scanStartBlock = object.scanStartBlock !== undefined && object.scanStartBlock !== null ? RegistryHeaderV2.fromPartial(object.scanStartBlock) : undefined;
    message.registeredAt = object.registeredAt !== undefined && object.registeredAt !== null ? RegistryBlockV2.fromPartial(object.registeredAt) : undefined;
    return message;
  }

};

function createBaseRegistryDerivedBindingV2(): RegistryDerivedBindingV2 {
  return {
    format: 0,
    naxaChainId: "",
    network: "",
    bitcoinGenesis: new Uint8Array(),
    recipient: new Uint8Array(),
    requestId: Long.UZERO,
    allocationIndex: Long.UZERO,
    path: [],
    walletId: new Uint8Array(),
    rootId: new Uint8Array(),
    rootBindingDigest: new Uint8Array(),
    generationRule: 0,
    initialKeyEpoch: Long.UZERO,
    script: new Uint8Array(),
    requestedAt: undefined,
    registration: undefined
  };
}

export const RegistryDerivedBindingV2 = {
  encode(message: RegistryDerivedBindingV2, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.format !== 0) {
      writer.uint32(8).uint32(message.format);
    }

    if (message.naxaChainId !== "") {
      writer.uint32(18).string(message.naxaChainId);
    }

    if (message.network !== "") {
      writer.uint32(26).string(message.network);
    }

    if (message.bitcoinGenesis.length !== 0) {
      writer.uint32(34).bytes(message.bitcoinGenesis);
    }

    if (message.recipient.length !== 0) {
      writer.uint32(42).bytes(message.recipient);
    }

    if (!message.requestId.isZero()) {
      writer.uint32(48).uint64(message.requestId);
    }

    if (!message.allocationIndex.isZero()) {
      writer.uint32(56).uint64(message.allocationIndex);
    }

    writer.uint32(66).fork();

    for (const v of message.path) {
      writer.uint32(v);
    }

    writer.ldelim();

    if (message.walletId.length !== 0) {
      writer.uint32(74).bytes(message.walletId);
    }

    if (message.rootId.length !== 0) {
      writer.uint32(82).bytes(message.rootId);
    }

    if (message.rootBindingDigest.length !== 0) {
      writer.uint32(90).bytes(message.rootBindingDigest);
    }

    if (message.generationRule !== 0) {
      writer.uint32(96).uint32(message.generationRule);
    }

    if (!message.initialKeyEpoch.isZero()) {
      writer.uint32(104).uint64(message.initialKeyEpoch);
    }

    if (message.script.length !== 0) {
      writer.uint32(114).bytes(message.script);
    }

    if (message.requestedAt !== undefined) {
      RegistryBlockV2.encode(message.requestedAt, writer.uint32(122).fork()).ldelim();
    }

    if (message.registration !== undefined) {
      RegistryRegistrationV2.encode(message.registration, writer.uint32(130).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): RegistryDerivedBindingV2 {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseRegistryDerivedBindingV2();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.format = reader.uint32();
          break;

        case 2:
          message.naxaChainId = reader.string();
          break;

        case 3:
          message.network = reader.string();
          break;

        case 4:
          message.bitcoinGenesis = reader.bytes();
          break;

        case 5:
          message.recipient = reader.bytes();
          break;

        case 6:
          message.requestId = (reader.uint64() as Long);
          break;

        case 7:
          message.allocationIndex = (reader.uint64() as Long);
          break;

        case 8:
          if ((tag & 7) === 2) {
            const end2 = reader.uint32() + reader.pos;

            while (reader.pos < end2) {
              message.path.push(reader.uint32());
            }
          } else {
            message.path.push(reader.uint32());
          }

          break;

        case 9:
          message.walletId = reader.bytes();
          break;

        case 10:
          message.rootId = reader.bytes();
          break;

        case 11:
          message.rootBindingDigest = reader.bytes();
          break;

        case 12:
          message.generationRule = reader.uint32();
          break;

        case 13:
          message.initialKeyEpoch = (reader.uint64() as Long);
          break;

        case 14:
          message.script = reader.bytes();
          break;

        case 15:
          message.requestedAt = RegistryBlockV2.decode(reader, reader.uint32());
          break;

        case 16:
          message.registration = RegistryRegistrationV2.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<RegistryDerivedBindingV2>): RegistryDerivedBindingV2 {
    const message = createBaseRegistryDerivedBindingV2();
    message.format = object.format ?? 0;
    message.naxaChainId = object.naxaChainId ?? "";
    message.network = object.network ?? "";
    message.bitcoinGenesis = object.bitcoinGenesis ?? new Uint8Array();
    message.recipient = object.recipient ?? new Uint8Array();
    message.requestId = object.requestId !== undefined && object.requestId !== null ? Long.fromValue(object.requestId) : Long.UZERO;
    message.allocationIndex = object.allocationIndex !== undefined && object.allocationIndex !== null ? Long.fromValue(object.allocationIndex) : Long.UZERO;
    message.path = object.path?.map(e => e) || [];
    message.walletId = object.walletId ?? new Uint8Array();
    message.rootId = object.rootId ?? new Uint8Array();
    message.rootBindingDigest = object.rootBindingDigest ?? new Uint8Array();
    message.generationRule = object.generationRule ?? 0;
    message.initialKeyEpoch = object.initialKeyEpoch !== undefined && object.initialKeyEpoch !== null ? Long.fromValue(object.initialKeyEpoch) : Long.UZERO;
    message.script = object.script ?? new Uint8Array();
    message.requestedAt = object.requestedAt !== undefined && object.requestedAt !== null ? RegistryBlockV2.fromPartial(object.requestedAt) : undefined;
    message.registration = object.registration !== undefined && object.registration !== null ? RegistryRegistrationV2.fromPartial(object.registration) : undefined;
    return message;
  }

};

function createBaseRegistryLegacyBindingV2(): RegistryLegacyBindingV2 {
  return {
    owner: new Uint8Array(),
    requestId: Long.UZERO,
    entry: undefined,
    requestedAt: undefined,
    registration: undefined
  };
}

export const RegistryLegacyBindingV2 = {
  encode(message: RegistryLegacyBindingV2, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.owner.length !== 0) {
      writer.uint32(10).bytes(message.owner);
    }

    if (!message.requestId.isZero()) {
      writer.uint32(16).uint64(message.requestId);
    }

    if (message.entry !== undefined) {
      LegacyApprovedAddressV2.encode(message.entry, writer.uint32(26).fork()).ldelim();
    }

    if (message.requestedAt !== undefined) {
      RegistryBlockV2.encode(message.requestedAt, writer.uint32(34).fork()).ldelim();
    }

    if (message.registration !== undefined) {
      RegistryRegistrationV2.encode(message.registration, writer.uint32(42).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): RegistryLegacyBindingV2 {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseRegistryLegacyBindingV2();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.owner = reader.bytes();
          break;

        case 2:
          message.requestId = (reader.uint64() as Long);
          break;

        case 3:
          message.entry = LegacyApprovedAddressV2.decode(reader, reader.uint32());
          break;

        case 4:
          message.requestedAt = RegistryBlockV2.decode(reader, reader.uint32());
          break;

        case 5:
          message.registration = RegistryRegistrationV2.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<RegistryLegacyBindingV2>): RegistryLegacyBindingV2 {
    const message = createBaseRegistryLegacyBindingV2();
    message.owner = object.owner ?? new Uint8Array();
    message.requestId = object.requestId !== undefined && object.requestId !== null ? Long.fromValue(object.requestId) : Long.UZERO;
    message.entry = object.entry !== undefined && object.entry !== null ? LegacyApprovedAddressV2.fromPartial(object.entry) : undefined;
    message.requestedAt = object.requestedAt !== undefined && object.requestedAt !== null ? RegistryBlockV2.fromPartial(object.requestedAt) : undefined;
    message.registration = object.registration !== undefined && object.registration !== null ? RegistryRegistrationV2.fromPartial(object.registration) : undefined;
    return message;
  }

};

function createBasePublicRegistryRevisionV2(): PublicRegistryRevisionV2 {
  return {
    revision: Long.UZERO,
    kind: 0,
    script: new Uint8Array(),
    controlId: Long.UZERO,
    provenanceKind: 0,
    rootBindingDigest: new Uint8Array(),
    binding: undefined,
    legacy: undefined,
    eventDigest: new Uint8Array(),
    controlDigest: new Uint8Array(),
    controlCount: Long.UZERO,
    registrationCount: Long.UZERO
  };
}

export const PublicRegistryRevisionV2 = {
  encode(message: PublicRegistryRevisionV2, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (!message.revision.isZero()) {
      writer.uint32(8).uint64(message.revision);
    }

    if (message.kind !== 0) {
      writer.uint32(16).uint32(message.kind);
    }

    if (message.script.length !== 0) {
      writer.uint32(26).bytes(message.script);
    }

    if (!message.controlId.isZero()) {
      writer.uint32(32).uint64(message.controlId);
    }

    if (message.provenanceKind !== 0) {
      writer.uint32(40).uint32(message.provenanceKind);
    }

    if (message.rootBindingDigest.length !== 0) {
      writer.uint32(50).bytes(message.rootBindingDigest);
    }

    if (message.binding !== undefined) {
      RegistryDerivedBindingV2.encode(message.binding, writer.uint32(58).fork()).ldelim();
    }

    if (message.legacy !== undefined) {
      RegistryLegacyBindingV2.encode(message.legacy, writer.uint32(66).fork()).ldelim();
    }

    if (message.eventDigest.length !== 0) {
      writer.uint32(82).bytes(message.eventDigest);
    }

    if (message.controlDigest.length !== 0) {
      writer.uint32(90).bytes(message.controlDigest);
    }

    if (!message.controlCount.isZero()) {
      writer.uint32(96).uint64(message.controlCount);
    }

    if (!message.registrationCount.isZero()) {
      writer.uint32(104).uint64(message.registrationCount);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): PublicRegistryRevisionV2 {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBasePublicRegistryRevisionV2();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.revision = (reader.uint64() as Long);
          break;

        case 2:
          message.kind = reader.uint32();
          break;

        case 3:
          message.script = reader.bytes();
          break;

        case 4:
          message.controlId = (reader.uint64() as Long);
          break;

        case 5:
          message.provenanceKind = reader.uint32();
          break;

        case 6:
          message.rootBindingDigest = reader.bytes();
          break;

        case 7:
          message.binding = RegistryDerivedBindingV2.decode(reader, reader.uint32());
          break;

        case 8:
          message.legacy = RegistryLegacyBindingV2.decode(reader, reader.uint32());
          break;

        case 10:
          message.eventDigest = reader.bytes();
          break;

        case 11:
          message.controlDigest = reader.bytes();
          break;

        case 12:
          message.controlCount = (reader.uint64() as Long);
          break;

        case 13:
          message.registrationCount = (reader.uint64() as Long);
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<PublicRegistryRevisionV2>): PublicRegistryRevisionV2 {
    const message = createBasePublicRegistryRevisionV2();
    message.revision = object.revision !== undefined && object.revision !== null ? Long.fromValue(object.revision) : Long.UZERO;
    message.kind = object.kind ?? 0;
    message.script = object.script ?? new Uint8Array();
    message.controlId = object.controlId !== undefined && object.controlId !== null ? Long.fromValue(object.controlId) : Long.UZERO;
    message.provenanceKind = object.provenanceKind ?? 0;
    message.rootBindingDigest = object.rootBindingDigest ?? new Uint8Array();
    message.binding = object.binding !== undefined && object.binding !== null ? RegistryDerivedBindingV2.fromPartial(object.binding) : undefined;
    message.legacy = object.legacy !== undefined && object.legacy !== null ? RegistryLegacyBindingV2.fromPartial(object.legacy) : undefined;
    message.eventDigest = object.eventDigest ?? new Uint8Array();
    message.controlDigest = object.controlDigest ?? new Uint8Array();
    message.controlCount = object.controlCount !== undefined && object.controlCount !== null ? Long.fromValue(object.controlCount) : Long.UZERO;
    message.registrationCount = object.registrationCount !== undefined && object.registrationCount !== null ? Long.fromValue(object.registrationCount) : Long.UZERO;
    return message;
  }

};