import { RegistrySnapshotRefV2, RegistrySnapshotRefV2SDKType, PublicRegistryRevisionV2, PublicRegistryRevisionV2SDKType } from "../btcregistry/registry";
import { PageRequest, PageRequestSDKType, PageResponse, PageResponseSDKType } from "../../cosmos/base/query/v1beta1/pagination";
import * as _m0 from "protobufjs/minimal";
import { DeepPartial, Long } from "../../helpers";
/** Params fixes the isolated Bitcoin header network and resource bounds. */

export interface Params {
  enabled: boolean;
  network: string;
  ruleVersion: number;
  maxBatch: number;
  maxRecords: number;
  maxRollback: number;
  evidence?: EvidenceParams;
  admission?: AdmissionParams;
  issuance?: IssuanceParams;
  withdrawal?: WithdrawalParams;
}
/** Params fixes the isolated Bitcoin header network and resource bounds. */

export interface ParamsSDKType {
  enabled: boolean;
  network: string;
  rule_version: number;
  max_batch: number;
  max_records: number;
  max_rollback: number;
  evidence?: EvidenceParamsSDKType;
  admission?: AdmissionParamsSDKType;
  issuance?: IssuanceParamsSDKType;
  withdrawal?: WithdrawalParamsSDKType;
}
/** IssuanceParams bind the isolated test asset and finite issuance limits. */

export interface IssuanceParams {
  enabled: boolean;
  assetId: number;
  denom: string;
  perOutputSat: Long;
  perBlockSat: Long;
  windowSat: Long;
  windowBlocks: Long;
  maxCredits: Long;
  maxInputs: number;
  maxOutputs: number;
  maxFactRecords: Long;
  maxFactBytes: Long;
  maxPositions: number;
  maxSpends: number;
}
/** IssuanceParams bind the isolated test asset and finite issuance limits. */

export interface IssuanceParamsSDKType {
  enabled: boolean;
  asset_id: number;
  denom: string;
  per_output_sat: Long;
  per_block_sat: Long;
  window_sat: Long;
  window_blocks: Long;
  max_credits: Long;
  max_inputs: number;
  max_outputs: number;
  max_fact_records: Long;
  max_fact_bytes: Long;
  max_positions: number;
  max_spends: number;
}
/** MsgCreditDeposit cannot override the registered recipient or output amount. */

export interface MsgCreditDeposit {
  sender: string;
  txRef?: TxEvidenceRef;
  vout: number;
  prevoutRefs: TxEvidenceRef[];
  ruleVersion: number;
}
/** MsgCreditDeposit cannot override the registered recipient or output amount. */

export interface MsgCreditDepositSDKType {
  sender: string;
  tx_ref?: TxEvidenceRefSDKType;
  vout: number;
  prevout_refs: TxEvidenceRefSDKType[];
  rule_version: number;
}
/** CreditView identifies a permanent, exactly-once credit. */

export interface CreditView {
  bitcoinGenesis: Uint8Array;
  txid: Uint8Array;
  vout: number;
  recipient: string;
  amountSat: Long;
  height: Long;
  journalId: Long;
  firstEvidence?: TxEvidenceRef;
}
/** CreditView identifies a permanent, exactly-once credit. */

export interface CreditViewSDKType {
  bitcoin_genesis: Uint8Array;
  txid: Uint8Array;
  vout: number;
  recipient: string;
  amount_sat: Long;
  height: Long;
  journal_id: Long;
  first_evidence?: TxEvidenceRefSDKType;
}
/** MsgCreditDepositResponse does not emit a second credit on a duplicate. */

export interface MsgCreditDepositResponse {
  /** MsgCreditDepositResponse does not emit a second credit on a duplicate. */
  credit?: CreditView;
  /** MsgCreditDepositResponse does not emit a second credit on a duplicate. */

  alreadyCredited: boolean;
}
/** MsgCreditDepositResponse does not emit a second credit on a duplicate. */

export interface MsgCreditDepositResponseSDKType {
  /** MsgCreditDepositResponse does not emit a second credit on a duplicate. */
  credit?: CreditViewSDKType;
  /** MsgCreditDepositResponse does not emit a second credit on a duplicate. */

  already_credited: boolean;
}
/** OutputClassification is a preview, never proof of unspentness or minting. */

export interface OutputClassification {
  vout: number;
  amountSat: Long;
  recipient: string;
  controlled: boolean;
  reasons: string[];
  eligibleForCreditChecks: boolean;
}
/** OutputClassification is a preview, never proof of unspentness or minting. */

export interface OutputClassificationSDKType {
  vout: number;
  amount_sat: Long;
  recipient: string;
  controlled: boolean;
  reasons: string[];
  eligible_for_credit_checks: boolean;
}
/** QueryDepositClassificationRequest supplies exact direct prevout references. */

export interface QueryDepositClassificationRequest {
  /** QueryDepositClassificationRequest supplies exact direct prevout references. */
  txRef?: TxEvidenceRef;
  /** QueryDepositClassificationRequest supplies exact direct prevout references. */

  prevoutRefs: TxEvidenceRef[];
}
/** QueryDepositClassificationRequest supplies exact direct prevout references. */

export interface QueryDepositClassificationRequestSDKType {
  /** QueryDepositClassificationRequest supplies exact direct prevout references. */
  tx_ref?: TxEvidenceRefSDKType;
  /** QueryDepositClassificationRequest supplies exact direct prevout references. */

  prevout_refs: TxEvidenceRefSDKType[];
}
/** QueryDepositClassificationResponse keeps preview and admission separate. */

export interface QueryDepositClassificationResponse {
  kind: string;
  outputs: OutputClassification[];
  feeKnown: boolean;
  feeSat: Long;
  tip?: HeaderTip;
  ruleVersion: number;
  verificationScope: string;
}
/** QueryDepositClassificationResponse keeps preview and admission separate. */

export interface QueryDepositClassificationResponseSDKType {
  kind: string;
  outputs: OutputClassificationSDKType[];
  fee_known: boolean;
  fee_sat: Long;
  tip?: HeaderTipSDKType;
  rule_version: number;
  verification_scope: string;
}
/** QueryCreditRequest uses a permanent outpoint, not a changing evidence position. */

export interface QueryCreditRequest {
  /** QueryCreditRequest uses a permanent outpoint, not a changing evidence position. */
  bitcoinGenesis: Uint8Array;
  /** QueryCreditRequest uses a permanent outpoint, not a changing evidence position. */

  txid: Uint8Array;
  /** QueryCreditRequest uses a permanent outpoint, not a changing evidence position. */

  vout: number;
}
/** QueryCreditRequest uses a permanent outpoint, not a changing evidence position. */

export interface QueryCreditRequestSDKType {
  /** QueryCreditRequest uses a permanent outpoint, not a changing evidence position. */
  bitcoin_genesis: Uint8Array;
  /** QueryCreditRequest uses a permanent outpoint, not a changing evidence position. */

  txid: Uint8Array;
  /** QueryCreditRequest uses a permanent outpoint, not a changing evidence position. */

  vout: number;
}
/** QueryCreditResponse returns only committed credits. */

export interface QueryCreditResponse {
  /** QueryCreditResponse returns only committed credits. */
  credit?: CreditView;
}
/** QueryCreditResponse returns only committed credits. */

export interface QueryCreditResponseSDKType {
  /** QueryCreditResponse returns only committed credits. */
  credit?: CreditViewSDKType;
}
/** QueryReserveSummaryRequest reads book accounting. */

export interface QueryReserveSummaryRequest {}
/** QueryReserveSummaryRequest reads book accounting. */

export interface QueryReserveSummaryRequestSDKType {}
/** QueryReserveSummaryResponse does not fabricate independent reserve observations. */

export interface QueryReserveSummaryResponse {
  reserveSat: Long;
  supplySat: Long;
  unissuedSat: Long;
  deficitSat: Long;
  paused: boolean;
  reconciling: boolean;
  reason: string;
  observedReserveStatus: string;
  tip?: HeaderTip;
  unissuedAvailableSat: Long;
  unissuedRestrictedSat: Long;
}
/** QueryReserveSummaryResponse does not fabricate independent reserve observations. */

export interface QueryReserveSummaryResponseSDKType {
  reserve_sat: Long;
  supply_sat: Long;
  unissued_sat: Long;
  deficit_sat: Long;
  paused: boolean;
  reconciling: boolean;
  reason: string;
  observed_reserve_status: string;
  tip?: HeaderTipSDKType;
  unissued_available_sat: Long;
  unissued_restricted_sat: Long;
}
/** QuerySourceRequest identifies one permanent source outpoint. */

export interface QuerySourceRequest {
  /** QuerySourceRequest identifies one permanent source outpoint. */
  bitcoinGenesis: Uint8Array;
  /** QuerySourceRequest identifies one permanent source outpoint. */

  txid: Uint8Array;
  /** QuerySourceRequest identifies one permanent source outpoint. */

  vout: number;
}
/** QuerySourceRequest identifies one permanent source outpoint. */

export interface QuerySourceRequestSDKType {
  /** QuerySourceRequest identifies one permanent source outpoint. */
  bitcoin_genesis: Uint8Array;
  /** QuerySourceRequest identifies one permanent source outpoint. */

  txid: Uint8Array;
  /** QuerySourceRequest identifies one permanent source outpoint. */

  vout: number;
}
/** QuerySourceResponse exposes the source without changing its accounting. */

export interface QuerySourceResponse {
  amountSat: Long;
  active: boolean;
  credited: boolean;
  restricted: boolean;
  reason: string;
}
/** QuerySourceResponse exposes the source without changing its accounting. */

export interface QuerySourceResponseSDKType {
  amount_sat: Long;
  active: boolean;
  credited: boolean;
  restricted: boolean;
  reason: string;
}
/** QueryJournalRequest uses a sequence cursor, with a hard page limit. */

export interface QueryJournalRequest {
  /** QueryJournalRequest uses a sequence cursor, with a hard page limit. */
  afterId: Long;
  /** QueryJournalRequest uses a sequence cursor, with a hard page limit. */

  limit: number;
}
/** QueryJournalRequest uses a sequence cursor, with a hard page limit. */

export interface QueryJournalRequestSDKType {
  /** QueryJournalRequest uses a sequence cursor, with a hard page limit. */
  after_id: Long;
  /** QueryJournalRequest uses a sequence cursor, with a hard page limit. */

  limit: number;
}
/** JournalEntry is one immutable provenance operation. */

export interface JournalEntry {
  /** JournalEntry is one immutable provenance operation. */
  id: Long;
  /** JournalEntry is one immutable provenance operation. */

  operation: string;
  /** JournalEntry is one immutable provenance operation. */

  txid: Uint8Array;
  /** JournalEntry is one immutable provenance operation. */

  vout: number;
  /** JournalEntry is one immutable provenance operation. */

  amountSat: Long;
  /** JournalEntry is one immutable provenance operation. */

  height: Long;
}
/** JournalEntry is one immutable provenance operation. */

export interface JournalEntrySDKType {
  /** JournalEntry is one immutable provenance operation. */
  id: Long;
  /** JournalEntry is one immutable provenance operation. */

  operation: string;
  /** JournalEntry is one immutable provenance operation. */

  txid: Uint8Array;
  /** JournalEntry is one immutable provenance operation. */

  vout: number;
  /** JournalEntry is one immutable provenance operation. */

  amount_sat: Long;
  /** JournalEntry is one immutable provenance operation. */

  height: Long;
}
/** QueryJournalResponse returns a bounded page. */

export interface QueryJournalResponse {
  /** QueryJournalResponse returns a bounded page. */
  entries: JournalEntry[];
  /** QueryJournalResponse returns a bounded page. */

  nextId: Long;
}
/** QueryJournalResponse returns a bounded page. */

export interface QueryJournalResponseSDKType {
  /** QueryJournalResponse returns a bounded page. */
  entries: JournalEntrySDKType[];
  /** QueryJournalResponse returns a bounded page. */

  next_id: Long;
}
/** AdmissionParams are immutable deterministic proposal budgets, not local health. */

export interface AdmissionParams {
  maxProofs: number;
  maxNeeds: number;
  maxBlocks: number;
  maxRawTxTotal: Long;
}
/** AdmissionParams are immutable deterministic proposal budgets, not local health. */

export interface AdmissionParamsSDKType {
  max_proofs: number;
  max_needs: number;
  max_blocks: number;
  max_raw_tx_total: Long;
}
/** HeaderTip identifies the selected chain and its invalidation revision. */

export interface HeaderTip {
  hash: Uint8Array;
  height: number;
  revision: Long;
  lastProgress: Long;
}
/** HeaderTip identifies the selected chain and its invalidation revision. */

export interface HeaderTipSDKType {
  hash: Uint8Array;
  height: number;
  revision: Long;
  last_progress: Long;
}
/** GenesisState initializes a disabled module unless explicitly enabled for regtest. */

export interface GenesisState {
  params?: Params;
  headerSnapshot: Uint8Array;
  registry?: RegistryGenesis;
  evidence?: EvidenceGenesis;
  issuanceSnapshot: Uint8Array;
  migrateLegacyFacts: boolean;
  tss?: TSSGenesis;
  withdrawalSnapshot: Uint8Array;
}
/** GenesisState initializes a disabled module unless explicitly enabled for regtest. */

export interface GenesisStateSDKType {
  params?: ParamsSDKType;
  header_snapshot: Uint8Array;
  registry?: RegistryGenesisSDKType;
  evidence?: EvidenceGenesisSDKType;
  issuance_snapshot: Uint8Array;
  migrate_legacy_facts: boolean;
  tss?: TSSGenesisSDKType;
  withdrawal_snapshot: Uint8Array;
}
/** TSS public state never includes a scalar, nonce or encrypted local share. */

export interface TSSCommittee {
  version: Long;
  walletId: Uint8Array;
  bitcoinGenesis: Uint8Array;
  algorithm: string;
  members: TSSMember[];
  requiredSigners: number;
  epoch: Long;
  rootId: Uint8Array;
  status: string;
}
/** TSS public state never includes a scalar, nonce or encrypted local share. */

export interface TSSCommitteeSDKType {
  version: Long;
  wallet_id: Uint8Array;
  bitcoin_genesis: Uint8Array;
  algorithm: string;
  members: TSSMemberSDKType[];
  required_signers: number;
  epoch: Long;
  root_id: Uint8Array;
  status: string;
}
export interface TSSMember {
  nodeId: string;
  slot: number;
  peerId: string;
  identityPublic: Uint8Array;
  dkgAuthPublic: Uint8Array;
  addresses: string[];
  /** Identity signature over the network/node-bound DKG authentication key. */

  dkgAuthSignature: Uint8Array;
}
export interface TSSMemberSDKType {
  node_id: string;
  slot: number;
  peer_id: string;
  identity_public: Uint8Array;
  dkg_auth_public: Uint8Array;
  addresses: string[];
  /** Identity signature over the network/node-bound DKG authentication key. */

  dkg_auth_signature: Uint8Array;
}
export interface TSSCeremony {
  taskId: Uint8Array;
  sequence: Long;
  attempt: Long;
  sessionId: Uint8Array;
  walletId: Uint8Array;
  operation: string;
  oldVersion: Long;
  next?: TSSCommittee;
  manifest: Uint8Array;
  validFromHeight: Long;
  validUntilHeight: Long;
  status: string;
  activationCertificate: Uint8Array;
  priorTaskId: Uint8Array;
  recoveryFromHeight: Long;
  recoveryUntilHeight: Long;
  recoveryCertificate: Uint8Array;
  recoveryPriorStatus: string;
}
export interface TSSCeremonySDKType {
  task_id: Uint8Array;
  sequence: Long;
  attempt: Long;
  session_id: Uint8Array;
  wallet_id: Uint8Array;
  operation: string;
  old_version: Long;
  next?: TSSCommitteeSDKType;
  manifest: Uint8Array;
  valid_from_height: Long;
  valid_until_height: Long;
  status: string;
  activation_certificate: Uint8Array;
  prior_task_id: Uint8Array;
  recovery_from_height: Long;
  recovery_until_height: Long;
  recovery_certificate: Uint8Array;
  recovery_prior_status: string;
}
export interface TSSGenesis {
  committees: TSSCommittee[];
  tasks: TSSCeremony[];
  lastSequence: Long;
  /** Versioned public namespace export; never local shares or nonce state. */

  publicSnapshot: Uint8Array;
}
export interface TSSGenesisSDKType {
  committees: TSSCommitteeSDKType[];
  tasks: TSSCeremonySDKType[];
  last_sequence: Long;
  /** Versioned public namespace export; never local shares or nonce state. */

  public_snapshot: Uint8Array;
}
export interface MsgProposeTSSConfig {
  authority: string;
  committee?: TSSCommittee;
  expectedVersion: Long;
}
export interface MsgProposeTSSConfigSDKType {
  authority: string;
  committee?: TSSCommitteeSDKType;
  expected_version: Long;
}
export interface MsgProposeTSSConfigResponse {}
export interface MsgProposeTSSConfigResponseSDKType {}
export interface MsgAuthorizeTSSCeremony {
  authority: string;
  task?: TSSCeremony;
}
export interface MsgAuthorizeTSSCeremonySDKType {
  authority: string;
  task?: TSSCeremonySDKType;
}
export interface MsgAuthorizeTSSCeremonyResponse {}
export interface MsgAuthorizeTSSCeremonyResponseSDKType {}
export interface MsgSubmitTSSActivation {
  sender: string;
  taskId: Uint8Array;
  certificate: Uint8Array;
}
export interface MsgSubmitTSSActivationSDKType {
  sender: string;
  task_id: Uint8Array;
  certificate: Uint8Array;
}
export interface MsgSubmitTSSActivationResponse {
  alreadyActive: boolean;
}
export interface MsgSubmitTSSActivationResponseSDKType {
  already_active: boolean;
}
/** Cancellation preserves the original task and session replay markers. */

export interface MsgCancelTSSCeremony {
  authority: string;
  taskId: Uint8Array;
}
/** Cancellation preserves the original task and session replay markers. */

export interface MsgCancelTSSCeremonySDKType {
  authority: string;
  task_id: Uint8Array;
}
export interface MsgCancelTSSCeremonyResponse {
  alreadyCancelled: boolean;
}
export interface MsgCancelTSSCeremonyResponseSDKType {
  already_cancelled: boolean;
}
export interface MsgAuthorizeTSSRecovery {
  authority: string;
  taskId: Uint8Array;
  originalCertificate: Uint8Array;
  validFromHeight: Long;
  validUntilHeight: Long;
}
export interface MsgAuthorizeTSSRecoverySDKType {
  authority: string;
  task_id: Uint8Array;
  original_certificate: Uint8Array;
  valid_from_height: Long;
  valid_until_height: Long;
}
export interface MsgAuthorizeTSSRecoveryResponse {}
export interface MsgAuthorizeTSSRecoveryResponseSDKType {}
/** MsgSubmitHeaders binds headers to the configured network and rule version. */

export interface MsgSubmitHeaders {
  sender: string;
  network: string;
  ruleVersion: number;
  headers: Uint8Array[];
}
/** MsgSubmitHeaders binds headers to the configured network and rule version. */

export interface MsgSubmitHeadersSDKType {
  sender: string;
  network: string;
  rule_version: number;
  headers: Uint8Array[];
}
/** MsgSubmitHeadersResponse distinguishes selection from a successful safety pause. */

export interface MsgSubmitHeadersResponse {
  tip?: HeaderTip;
  selected: boolean;
  recoveryRequired: boolean;
  commonAncestor: Uint8Array;
  removed: Uint8Array[];
  added: Uint8Array[];
}
/** MsgSubmitHeadersResponse distinguishes selection from a successful safety pause. */

export interface MsgSubmitHeadersResponseSDKType {
  tip?: HeaderTipSDKType;
  selected: boolean;
  recovery_required: boolean;
  common_ancestor: Uint8Array;
  removed: Uint8Array[];
  added: Uint8Array[];
}
/** QueryStatusRequest requests the current height's header status. */

export interface QueryStatusRequest {}
/** QueryStatusRequest requests the current height's header status. */

export interface QueryStatusRequestSDKType {}
/** QueryStatusResponse keeps header readiness separate from issuance readiness. */

export interface QueryStatusResponse {
  params?: Params;
  tip?: HeaderTip;
  ready: boolean;
  recoveryRequired: boolean;
  issuanceReady: boolean;
}
/** QueryStatusResponse keeps header readiness separate from issuance readiness. */

export interface QueryStatusResponseSDKType {
  params?: ParamsSDKType;
  tip?: HeaderTipSDKType;
  ready: boolean;
  recovery_required: boolean;
  issuance_ready: boolean;
}
/** QueryHeaderRequest uses chainhash raw bytes, not reversed display hex. */

export interface QueryHeaderRequest {
  /** QueryHeaderRequest uses chainhash raw bytes, not reversed display hex. */
  hash: Uint8Array;
}
/** QueryHeaderRequest uses chainhash raw bytes, not reversed display hex. */

export interface QueryHeaderRequestSDKType {
  /** QueryHeaderRequest uses chainhash raw bytes, not reversed display hex. */
  hash: Uint8Array;
}
/** QueryHeaderResponse includes canonical membership and guarded confirmations. */

export interface QueryHeaderResponse {
  header: Uint8Array;
  height: number;
  cumulativeWork: Uint8Array;
  canonical: boolean;
  confirmations: number;
  ready: boolean;
  revision: Long;
}
/** QueryHeaderResponse includes canonical membership and guarded confirmations. */

export interface QueryHeaderResponseSDKType {
  header: Uint8Array;
  height: number;
  cumulative_work: Uint8Array;
  canonical: boolean;
  confirmations: number;
  ready: boolean;
  revision: Long;
}
/** ApprovedAddress is a fixed public test mapping, not a key-ownership proof. */

export interface ApprovedAddress {
  recipient: string;
  script: Uint8Array;
  custodyKeyId: string;
  derivationReference: string;
  generationReference: string;
  keyEpoch: Long;
  ruleVersion: number;
}
/** ApprovedAddress is a fixed public test mapping, not a key-ownership proof. */

export interface ApprovedAddressSDKType {
  recipient: string;
  script: Uint8Array;
  custody_key_id: string;
  derivation_reference: string;
  generation_reference: string;
  key_epoch: Long;
  rule_version: number;
}
/** RegistryConfig is immutable and disabled by default. It contains no secrets. */

export interface RegistryConfig {
  enabled: boolean;
  naxaChainId: string;
  network: string;
  bitcoinGenesis: Uint8Array;
  scanAnchor?: HeaderTip;
  generators: string[];
  maxAddresses: number;
  entries: ApprovedAddress[];
  controlScripts: Uint8Array[];
}
/** RegistryConfig is immutable and disabled by default. It contains no secrets. */

export interface RegistryConfigSDKType {
  enabled: boolean;
  naxa_chain_id: string;
  network: string;
  bitcoin_genesis: Uint8Array;
  scan_anchor?: HeaderTipSDKType;
  generators: string[];
  max_addresses: number;
  entries: ApprovedAddressSDKType[];
  control_scripts: Uint8Array[];
}
/** RegistryGenesis imports a completely validated, bounded operational snapshot. */

export interface RegistryGenesis {
  config?: RegistryConfig;
  snapshot: Uint8Array;
  derivedSnapshot: Uint8Array;
}
/** RegistryGenesis imports a completely validated, bounded operational snapshot. */

export interface RegistryGenesisSDKType {
  config?: RegistryConfigSDKType;
  snapshot: Uint8Array;
  derived_snapshot: Uint8Array;
}
/** MsgRequestDepositAddress cannot specify another user or a Bitcoin script. */

export interface MsgRequestDepositAddress {
  sender: string;
  network: string;
  ruleVersion: number;
}
/** MsgRequestDepositAddress cannot specify another user or a Bitcoin script. */

export interface MsgRequestDepositAddressSDKType {
  sender: string;
  network: string;
  rule_version: number;
}
/** MsgFinalizeDepositAddress carries public evidence, never a caller-selected tip. */

export interface MsgFinalizeDepositAddress {
  sender: string;
  network: string;
  ruleVersion: number;
  requestId: Long;
  evidence?: ApprovedAddress;
}
/** MsgFinalizeDepositAddress carries public evidence, never a caller-selected tip. */

export interface MsgFinalizeDepositAddressSDKType {
  sender: string;
  network: string;
  rule_version: number;
  request_id: Long;
  evidence?: ApprovedAddressSDKType;
}
/** DepositAddressView hides candidate scripts until registration has committed. */

export interface DepositAddressView {
  status: string;
  requestId: Long;
  registrationId: Long;
  recipient: string;
  script: Uint8Array;
  displayAddress: string;
  custodyKeyId: string;
  derivationReference: string;
  generationReference: string;
  initialKeyEpoch: Long;
  generationRuleVersion: number;
  scanStartBlock?: HeaderTip;
  registryVersion: Long;
  requestedHeight: Long;
  requestedBlockId: Uint8Array;
  registeredHeight: Long;
  registeredBlockId: Uint8Array;
  headReady: boolean;
  issuanceReady: boolean;
  network: string;
  bitcoinGenesis: Uint8Array;
  naxaChainId: string;
  scanAnchor?: HeaderTip;
  registryFormat: number;
  allocationIndex: Long;
  derivationPath: number[];
  walletId: Uint8Array;
  rootId: Uint8Array;
  rootBindingDigest: Uint8Array;
}
/** DepositAddressView hides candidate scripts until registration has committed. */

export interface DepositAddressViewSDKType {
  status: string;
  request_id: Long;
  registration_id: Long;
  recipient: string;
  script: Uint8Array;
  display_address: string;
  custody_key_id: string;
  derivation_reference: string;
  generation_reference: string;
  initial_key_epoch: Long;
  generation_rule_version: number;
  scan_start_block?: HeaderTipSDKType;
  registry_version: Long;
  requested_height: Long;
  requested_block_id: Uint8Array;
  registered_height: Long;
  registered_block_id: Uint8Array;
  head_ready: boolean;
  issuance_ready: boolean;
  network: string;
  bitcoin_genesis: Uint8Array;
  naxa_chain_id: string;
  scan_anchor?: HeaderTipSDKType;
  registry_format: number;
  allocation_index: Long;
  derivation_path: number[];
  wallet_id: Uint8Array;
  root_id: Uint8Array;
  root_binding_digest: Uint8Array;
}
/** MsgRequestDepositAddressResponse identifies an inert retry or new reservation. */

export interface MsgRequestDepositAddressResponse {
  address?: DepositAddressView;
  created: boolean;
}
/** MsgRequestDepositAddressResponse identifies an inert retry or new reservation. */

export interface MsgRequestDepositAddressResponseSDKType {
  address?: DepositAddressViewSDKType;
  created: boolean;
}
/** MsgFinalizeDepositAddressResponse is ownership, not a Bitcoin credit result. */

export interface MsgFinalizeDepositAddressResponse {
  address?: DepositAddressView;
  created: boolean;
}
/** MsgFinalizeDepositAddressResponse is ownership, not a Bitcoin credit result. */

export interface MsgFinalizeDepositAddressResponseSDKType {
  address?: DepositAddressViewSDKType;
  created: boolean;
}
/** QueryDepositAddressRequest is scoped by the SDK historical query height. */

export interface QueryDepositAddressRequest {
  /** QueryDepositAddressRequest is scoped by the SDK historical query height. */
  recipient: string;
  /** QueryDepositAddressRequest is scoped by the SDK historical query height. */

  network: string;
}
/** QueryDepositAddressRequest is scoped by the SDK historical query height. */

export interface QueryDepositAddressRequestSDKType {
  /** QueryDepositAddressRequest is scoped by the SDK historical query height. */
  recipient: string;
  /** QueryDepositAddressRequest is scoped by the SDK historical query height. */

  network: string;
}
/** QueryLookupScriptRequest resolves script identity without scanner attribution. */

export interface QueryLookupScriptRequest {
  /** QueryLookupScriptRequest resolves script identity without scanner attribution. */
  script: Uint8Array;
  /** QueryLookupScriptRequest resolves script identity without scanner attribution. */

  network: string;
  /** QueryLookupScriptRequest resolves script identity without scanner attribution. */

  snapshot?: RegistrySnapshotRef;
}
/** QueryLookupScriptRequest resolves script identity without scanner attribution. */

export interface QueryLookupScriptRequestSDKType {
  /** QueryLookupScriptRequest resolves script identity without scanner attribution. */
  script: Uint8Array;
  /** QueryLookupScriptRequest resolves script identity without scanner attribution. */

  network: string;
  /** QueryLookupScriptRequest resolves script identity without scanner attribution. */

  snapshot?: RegistrySnapshotRefSDKType;
}
/** QueryDepositAddressResponse reports binding and current safety separately. */

export interface QueryDepositAddressResponse {
  /** QueryDepositAddressResponse reports binding and current safety separately. */
  address?: DepositAddressView;
}
/** QueryDepositAddressResponse reports binding and current safety separately. */

export interface QueryDepositAddressResponseSDKType {
  /** QueryDepositAddressResponse reports binding and current safety separately. */
  address?: DepositAddressViewSDKType;
}
/** QueryLookupScriptResponse reports the unique binding for an exact script. */

export interface QueryLookupScriptResponse {
  /** QueryLookupScriptResponse reports the unique binding for an exact script. */
  address?: DepositAddressView;
  /** QueryLookupScriptResponse reports the unique binding for an exact script. */

  snapshot?: RegistrySnapshotRef;
}
/** QueryLookupScriptResponse reports the unique binding for an exact script. */

export interface QueryLookupScriptResponseSDKType {
  /** QueryLookupScriptResponse reports the unique binding for an exact script. */
  address?: DepositAddressViewSDKType;
  /** QueryLookupScriptResponse reports the unique binding for an exact script. */

  snapshot?: RegistrySnapshotRefSDKType;
}
/** ScriptSetPayload preserves D10's frozen field numbers and canonical wire body. */

export interface ScriptSetPayload {
  bitcoinGenesis: Uint8Array;
  version: Long;
  scripts: Uint8Array[];
}
/** ScriptSetPayload preserves D10's frozen field numbers and canonical wire body. */

export interface ScriptSetPayloadSDKType {
  bitcoin_genesis: Uint8Array;
  version: Long;
  scripts: Uint8Array[];
}
/** RegistrySnapshotRef is an exact state locator, not an issuance permission. */

export interface RegistrySnapshotRef {
  naxaChainId: string;
  network: string;
  bitcoinGenesis: Uint8Array;
  naxaHeight: Long;
  naxaBlockId: Uint8Array;
  registryVersion: Long;
  snapshotDigest: Uint8Array;
  controlScriptDigest: Uint8Array;
}
/** RegistrySnapshotRef is an exact state locator, not an issuance permission. */

export interface RegistrySnapshotRefSDKType {
  naxa_chain_id: string;
  network: string;
  bitcoin_genesis: Uint8Array;
  naxa_height: Long;
  naxa_block_id: Uint8Array;
  registry_version: Long;
  snapshot_digest: Uint8Array;
  control_script_digest: Uint8Array;
}
/** QueryRegistrySnapshotRequest uses standard SDK height metadata and key paging. */

export interface QueryRegistrySnapshotRequest {
  snapshot?: RegistrySnapshotRef;
  pagination?: PageRequest;
}
/** QueryRegistrySnapshotRequest uses standard SDK height metadata and key paging. */

export interface QueryRegistrySnapshotRequestSDKType {
  snapshot?: RegistrySnapshotRefSDKType;
  pagination?: PageRequestSDKType;
}
/** QueryRegistrySnapshotResponse repeats the full bounded immutable control set. */

export interface QueryRegistrySnapshotResponse {
  snapshot?: RegistrySnapshotRef;
  addresses: DepositAddressView[];
  controlScripts: Uint8Array[];
  scanAnchor?: HeaderTip;
  acceptedTip?: HeaderTip;
  headReady: boolean;
  issuanceReady: boolean;
  pagination?: PageResponse;
}
/** QueryRegistrySnapshotResponse repeats the full bounded immutable control set. */

export interface QueryRegistrySnapshotResponseSDKType {
  snapshot?: RegistrySnapshotRefSDKType;
  addresses: DepositAddressViewSDKType[];
  control_scripts: Uint8Array[];
  scan_anchor?: HeaderTipSDKType;
  accepted_tip?: HeaderTipSDKType;
  head_ready: boolean;
  issuance_ready: boolean;
  pagination?: PageResponseSDKType;
}
/** QueryRegistryChangesRequest fixes the inclusive upper registration version. */

export interface QueryRegistryChangesRequest {
  snapshot?: RegistrySnapshotRef;
  afterVersion: Long;
  toVersion: Long;
  pagination?: PageRequest;
}
/** QueryRegistryChangesRequest fixes the inclusive upper registration version. */

export interface QueryRegistryChangesRequestSDKType {
  snapshot?: RegistrySnapshotRefSDKType;
  after_version: Long;
  to_version: Long;
  pagination?: PageRequestSDKType;
}
/** QueryRegistryChangesResponse contains registrations in (after,to] only. */

export interface QueryRegistryChangesResponse {
  snapshot?: RegistrySnapshotRef;
  addresses: DepositAddressView[];
  afterVersion: Long;
  toVersion: Long;
  pagination?: PageResponse;
}
/** QueryRegistryChangesResponse contains registrations in (after,to] only. */

export interface QueryRegistryChangesResponseSDKType {
  snapshot?: RegistrySnapshotRefSDKType;
  addresses: DepositAddressViewSDKType[];
  after_version: Long;
  to_version: Long;
  pagination?: PageResponseSDKType;
}
/**
 * EvidenceParams are immutable isolated-regtest storage/confirmation limits.
 * Absent legacy configuration is interpreted as disabled, never auto-enabled.
 */

export interface EvidenceParams {
  enabled: boolean;
  confirmationDepth: number;
  maxRecords: Long;
  maxBytes: Long;
  maxPositionRefs: number;
}
/**
 * EvidenceParams are immutable isolated-regtest storage/confirmation limits.
 * Absent legacy configuration is interpreted as disabled, never auto-enabled.
 */

export interface EvidenceParamsSDKType {
  enabled: boolean;
  confirmation_depth: number;
  max_records: Long;
  max_bytes: Long;
  max_position_refs: number;
}
/** EvidenceGenesis restores a complete audited namespace, not public RPC data. */

export interface EvidenceGenesis {
  snapshot: Uint8Array;
  migrateLegacy: boolean;
}
/** EvidenceGenesis restores a complete audited namespace, not public RPC data. */

export interface EvidenceGenesisSDKType {
  snapshot: Uint8Array;
  migrate_legacy: boolean;
}
/** TxEvidenceRef uses raw Bitcoin hash bytes; it is not an ownership claim. */

export interface TxEvidenceRef {
  bitcoinGenesis: Uint8Array;
  blockHash: Uint8Array;
  txIndex: number;
  txid: Uint8Array;
}
/** TxEvidenceRef uses raw Bitcoin hash bytes; it is not an ownership claim. */

export interface TxEvidenceRefSDKType {
  bitcoin_genesis: Uint8Array;
  block_hash: Uint8Array;
  tx_index: number;
  txid: Uint8Array;
}
/** MsgSubmitTxEvidence is a paid permissionless transaction-level proof. */

export interface MsgSubmitTxEvidence {
  sender: string;
  network: string;
  ruleVersion: number;
  bitcoinGenesis: Uint8Array;
  blockHash: Uint8Array;
  txIndex: number;
  rawTx: Uint8Array;
  merkleSiblings: Uint8Array[];
}
/** MsgSubmitTxEvidence is a paid permissionless transaction-level proof. */

export interface MsgSubmitTxEvidenceSDKType {
  sender: string;
  network: string;
  rule_version: number;
  bitcoin_genesis: Uint8Array;
  block_hash: Uint8Array;
  tx_index: number;
  raw_tx: Uint8Array;
  merkle_siblings: Uint8Array[];
}
/** TxEvidenceView separates current inclusion from actual-position/UTXO authority. */

export interface TxEvidenceView {
  ref?: TxEvidenceRef;
  rawTx: Uint8Array;
  merkleSiblings: Uint8Array[];
  inclusionHeight: number;
  headerReady: boolean;
  canonical: boolean;
  confirmations: Long;
  confirmed: boolean;
  positionBinding: string;
  issuanceReady: boolean;
  verificationScope: string;
}
/** TxEvidenceView separates current inclusion from actual-position/UTXO authority. */

export interface TxEvidenceViewSDKType {
  ref?: TxEvidenceRefSDKType;
  raw_tx: Uint8Array;
  merkle_siblings: Uint8Array[];
  inclusion_height: number;
  header_ready: boolean;
  canonical: boolean;
  confirmations: Long;
  confirmed: boolean;
  position_binding: string;
  issuance_ready: boolean;
  verification_scope: string;
}
/** MsgSubmitTxEvidenceResponse reports storage only, never a credit receipt. */

export interface MsgSubmitTxEvidenceResponse {
  evidence?: TxEvidenceView;
  duplicate: boolean;
}
/** MsgSubmitTxEvidenceResponse reports storage only, never a credit receipt. */

export interface MsgSubmitTxEvidenceResponseSDKType {
  evidence?: TxEvidenceViewSDKType;
  duplicate: boolean;
}
/** QueryTxEvidenceRequest selects one exact candidate; no unbounded listing. */

export interface QueryTxEvidenceRequest {
  network: string;
  ref?: TxEvidenceRef;
}
/** QueryTxEvidenceRequest selects one exact candidate; no unbounded listing. */

export interface QueryTxEvidenceRequestSDKType {
  network: string;
  ref?: TxEvidenceRefSDKType;
}
/** QueryTxEvidenceResponse preserves orphan audit bytes without issuance rights. */

export interface QueryTxEvidenceResponse {
  evidence?: TxEvidenceView;
}
/** QueryTxEvidenceResponse preserves orphan audit bytes without issuance rights. */

export interface QueryTxEvidenceResponseSDKType {
  evidence?: TxEvidenceViewSDKType;
}
/** TSSState returns at most 32 sequenced public tasks from a fixed query height. */

export interface QueryTSSStateRequest {
  walletId: Uint8Array;
  taskId: Uint8Array;
  afterSequence: Long;
}
/** TSSState returns at most 32 sequenced public tasks from a fixed query height. */

export interface QueryTSSStateRequestSDKType {
  wallet_id: Uint8Array;
  task_id: Uint8Array;
  after_sequence: Long;
}
export interface QueryTSSStateResponse {
  current?: TSSCommittee;
  pending?: TSSCommittee;
  tasks: TSSCeremony[];
  lastSequence: Long;
  nextSequence: Long;
  height: Long;
}
export interface QueryTSSStateResponseSDKType {
  current?: TSSCommitteeSDKType;
  pending?: TSSCommitteeSDKType;
  tasks: TSSCeremonySDKType[];
  last_sequence: Long;
  next_sequence: Long;
  height: Long;
}
/** Governance selects an activated root; it cannot inject its own public point. */

export interface MsgConfigureTSSAddressPolicy {
  authority: string;
  expectedPolicyVersion: Long;
  walletId: Uint8Array;
  rootId: Uint8Array;
  generationRule: number;
  branch: number;
  enabled: boolean;
}
/** Governance selects an activated root; it cannot inject its own public point. */

export interface MsgConfigureTSSAddressPolicySDKType {
  authority: string;
  expected_policy_version: Long;
  wallet_id: Uint8Array;
  root_id: Uint8Array;
  generation_rule: number;
  branch: number;
  enabled: boolean;
}
export interface MsgConfigureTSSAddressPolicyResponse {
  policyVersion: Long;
}
export interface MsgConfigureTSSAddressPolicyResponseSDKType {
  policy_version: Long;
}
/** Any fee payer may finalize only the stored recipient/request binding. */

export interface MsgFinalizeDerivedDepositAddress {
  sender: string;
  recipient: string;
  requestId: Long;
}
/** Any fee payer may finalize only the stored recipient/request binding. */

export interface MsgFinalizeDerivedDepositAddressSDKType {
  sender: string;
  recipient: string;
  request_id: Long;
}
export interface MsgFinalizeDerivedDepositAddressResponse {
  address?: DepositAddressView;
  created: boolean;
}
export interface MsgFinalizeDerivedDepositAddressResponseSDKType {
  address?: DepositAddressViewSDKType;
  created: boolean;
}
export interface TSSAddressPolicyView {
  registryFormat: number;
  policyVersion: Long;
  naxaChainId: string;
  network: string;
  bitcoinGenesis: Uint8Array;
  walletId: Uint8Array;
  rootId: Uint8Array;
  rootPoint: Uint8Array;
  chainCode: Uint8Array;
  generationRule: number;
  branch: number;
  enabled: boolean;
  configuredKeyEpoch: Long;
  addressCapacity: Long;
}
export interface TSSAddressPolicyViewSDKType {
  registry_format: number;
  policy_version: Long;
  naxa_chain_id: string;
  network: string;
  bitcoin_genesis: Uint8Array;
  wallet_id: Uint8Array;
  root_id: Uint8Array;
  root_point: Uint8Array;
  chain_code: Uint8Array;
  generation_rule: number;
  branch: number;
  enabled: boolean;
  configured_key_epoch: Long;
  address_capacity: Long;
}
export interface QueryTSSAddressPolicyRequest {}
export interface QueryTSSAddressPolicyRequestSDKType {}
export interface QueryTSSAddressPolicyResponse {
  configured: boolean;
  policy?: TSSAddressPolicyView;
  paused: boolean;
  revision: Long;
  safetyStateVersion: Long;
}
export interface QueryTSSAddressPolicyResponseSDKType {
  configured: boolean;
  policy?: TSSAddressPolicyViewSDKType;
  paused: boolean;
  revision: Long;
  safety_state_version: Long;
}
export interface QueryRegistryManifestV2Request {}
export interface QueryRegistryManifestV2RequestSDKType {}
export interface QueryRegistryManifestV2Response {
  snapshot?: RegistrySnapshotRefV2;
}
export interface QueryRegistryManifestV2ResponseSDKType {
  snapshot?: RegistrySnapshotRefV2SDKType;
}
export interface QueryRegistryRevisionsV2Request {
  snapshot?: RegistrySnapshotRefV2;
  afterRevision: Long;
  limit: number;
}
export interface QueryRegistryRevisionsV2RequestSDKType {
  snapshot?: RegistrySnapshotRefV2SDKType;
  after_revision: Long;
  limit: number;
}
export interface QueryRegistryRevisionsV2Response {
  snapshot?: RegistrySnapshotRefV2;
  events: PublicRegistryRevisionV2[];
  nextRevision: Long;
  complete: boolean;
}
export interface QueryRegistryRevisionsV2ResponseSDKType {
  snapshot?: RegistrySnapshotRefV2SDKType;
  events: PublicRegistryRevisionV2SDKType[];
  next_revision: Long;
  complete: boolean;
}
/** Withdrawal state is public. No signature or private share is accepted here. */

export interface WithdrawalParams {
  enabled: boolean;
  version: Long;
  minimumOutputSat: Long;
  minGrossSat: Long;
  maxGrossSat: Long;
  minRate: Long;
  maxRate: Long;
  maxFeeSat: Long;
  ttl: Long;
  maxOpen: Long;
  perOwnerOpen: Long;
}
/** Withdrawal state is public. No signature or private share is accepted here. */

export interface WithdrawalParamsSDKType {
  enabled: boolean;
  version: Long;
  minimum_output_sat: Long;
  min_gross_sat: Long;
  max_gross_sat: Long;
  min_rate: Long;
  max_rate: Long;
  max_fee_sat: Long;
  ttl: Long;
  max_open: Long;
  per_owner_open: Long;
}
export interface WithdrawalOutpoint {
  txid: Uint8Array;
  vout: number;
}
export interface WithdrawalOutpointSDKType {
  txid: Uint8Array;
  vout: number;
}
export interface WithdrawalView {
  requestId: Uint8Array;
  owner: string;
  state: string;
  grossSat: Long;
  minReceiveSat: Long;
  maxFeeSat: Long;
  revision: Long;
  destinationScript: Uint8Array;
  contractJson: Uint8Array;
}
export interface WithdrawalViewSDKType {
  request_id: Uint8Array;
  owner: string;
  state: string;
  gross_sat: Long;
  min_receive_sat: Long;
  max_fee_sat: Long;
  revision: Long;
  destination_script: Uint8Array;
  contract_json: Uint8Array;
}
export interface WithdrawalPlanView {
  planId: Uint8Array;
  requestId: Uint8Array;
  revision: Long;
  state: string;
  expiryHeight: Long;
  receiveSat: Long;
  feeSat: Long;
  changeSat: Long;
  vsize: Long;
  unsignedTx: Uint8Array;
  contractJson: Uint8Array;
  validationStatus: string;
}
export interface WithdrawalPlanViewSDKType {
  plan_id: Uint8Array;
  request_id: Uint8Array;
  revision: Long;
  state: string;
  expiry_height: Long;
  receive_sat: Long;
  fee_sat: Long;
  change_sat: Long;
  vsize: Long;
  unsigned_tx: Uint8Array;
  contract_json: Uint8Array;
  validation_status: string;
}
export interface MsgConfigureWithdrawalParams {
  authority: string;
  params?: WithdrawalParams;
}
export interface MsgConfigureWithdrawalParamsSDKType {
  authority: string;
  params?: WithdrawalParamsSDKType;
}
export interface MsgConfigureWithdrawalParamsResponse {}
export interface MsgConfigureWithdrawalParamsResponseSDKType {}
export interface MsgRequestWithdrawal {
  owner: string;
  clientId: Uint8Array;
  destination: string;
  grossSat: Long;
  minReceiveSat: Long;
  maxFeeSat: Long;
}
export interface MsgRequestWithdrawalSDKType {
  owner: string;
  client_id: Uint8Array;
  destination: string;
  gross_sat: Long;
  min_receive_sat: Long;
  max_fee_sat: Long;
}
export interface MsgRequestWithdrawalResponse {
  request?: WithdrawalView;
  alreadyRequested: boolean;
}
export interface MsgRequestWithdrawalResponseSDKType {
  request?: WithdrawalViewSDKType;
  already_requested: boolean;
}
export interface MsgProposeWithdrawalPlan {
  sender: string;
  requestId: Uint8Array;
  inputs: WithdrawalOutpoint[];
  feeRateSatVb: Long;
}
export interface MsgProposeWithdrawalPlanSDKType {
  sender: string;
  request_id: Uint8Array;
  inputs: WithdrawalOutpointSDKType[];
  fee_rate_sat_vb: Long;
}
export interface MsgProposeWithdrawalPlanResponse {
  plan?: WithdrawalPlanView;
}
export interface MsgProposeWithdrawalPlanResponseSDKType {
  plan?: WithdrawalPlanViewSDKType;
}
export interface MsgRevokeWithdrawalPlan {
  owner: string;
  requestId: Uint8Array;
}
export interface MsgRevokeWithdrawalPlanSDKType {
  owner: string;
  request_id: Uint8Array;
}
export interface MsgRevokeWithdrawalPlanResponse {}
export interface MsgRevokeWithdrawalPlanResponseSDKType {}
export interface MsgCancelWithdrawal {
  owner: string;
  requestId: Uint8Array;
}
export interface MsgCancelWithdrawalSDKType {
  owner: string;
  request_id: Uint8Array;
}
export interface MsgCancelWithdrawalResponse {}
export interface MsgCancelWithdrawalResponseSDKType {}
export interface QueryWithdrawalParamsRequest {}
export interface QueryWithdrawalParamsRequestSDKType {}
export interface QueryWithdrawalParamsResponse {
  params?: WithdrawalParams;
  openRequests: Long;
  lockedSat: Long;
}
export interface QueryWithdrawalParamsResponseSDKType {
  params?: WithdrawalParamsSDKType;
  open_requests: Long;
  locked_sat: Long;
}
export interface QueryWithdrawalRequest {
  requestId: Uint8Array;
}
export interface QueryWithdrawalRequestSDKType {
  request_id: Uint8Array;
}
export interface QueryWithdrawalResponse {
  request?: WithdrawalView;
}
export interface QueryWithdrawalResponseSDKType {
  request?: WithdrawalViewSDKType;
}
export interface QueryWithdrawalsRequest {
  owner: string;
  limit: Long;
  pageKey: Uint8Array;
}
export interface QueryWithdrawalsRequestSDKType {
  owner: string;
  limit: Long;
  page_key: Uint8Array;
}
/** A dedicated bounded index, independent of the per-owner history query. */

export interface QueryWithdrawalPaymentCandidatesRequest {
  /** A dedicated bounded index, independent of the per-owner history query. */
  limit: number;
  /** A dedicated bounded index, independent of the per-owner history query. */

  pageKey: Uint8Array;
}
/** A dedicated bounded index, independent of the per-owner history query. */

export interface QueryWithdrawalPaymentCandidatesRequestSDKType {
  /** A dedicated bounded index, independent of the per-owner history query. */
  limit: number;
  /** A dedicated bounded index, independent of the per-owner history query. */

  page_key: Uint8Array;
}
export interface QueryWithdrawalPaymentCandidatesResponse {
  permitIds: Uint8Array[];
  nextKey: Uint8Array;
}
export interface QueryWithdrawalPaymentCandidatesResponseSDKType {
  permit_ids: Uint8Array[];
  next_key: Uint8Array;
}
export interface QueryWithdrawalsResponse {
  requests: WithdrawalView[];
  nextKey: Uint8Array;
}
export interface QueryWithdrawalsResponseSDKType {
  requests: WithdrawalViewSDKType[];
  next_key: Uint8Array;
}
export interface QueryWithdrawalPlanRequest {
  requestId: Uint8Array;
  revision: Long;
}
export interface QueryWithdrawalPlanRequestSDKType {
  request_id: Uint8Array;
  revision: Long;
}
export interface QueryWithdrawalPlanResponse {
  plan?: WithdrawalPlanView;
}
export interface QueryWithdrawalPlanResponseSDKType {
  plan?: WithdrawalPlanViewSDKType;
}
export interface QueryWithdrawalInputRequest {
  txid: Uint8Array;
  vout: number;
}
export interface QueryWithdrawalInputRequestSDKType {
  txid: Uint8Array;
  vout: number;
}
export interface QueryWithdrawalInputResponse {
  reserved: boolean;
  requestId: Uint8Array;
  planId: Uint8Array;
  revision: Long;
}
export interface QueryWithdrawalInputResponseSDKType {
  reserved: boolean;
  request_id: Uint8Array;
  plan_id: Uint8Array;
  revision: Long;
}
/** Signing messages carry immutable public contracts; no arbitrary digest signing. */

export interface MsgAuthorizeWithdrawal {
  sender: string;
  requestId: Uint8Array;
  planId: Uint8Array;
}
/** Signing messages carry immutable public contracts; no arbitrary digest signing. */

export interface MsgAuthorizeWithdrawalSDKType {
  sender: string;
  request_id: Uint8Array;
  plan_id: Uint8Array;
}
export interface MsgAuthorizeWithdrawalResponse {
  permitJson: Uint8Array;
}
export interface MsgAuthorizeWithdrawalResponseSDKType {
  permit_json: Uint8Array;
}
export interface MsgStartWithdrawalSignAttempt {
  sender: string;
  permitId: Uint8Array;
  signers: number[];
}
export interface MsgStartWithdrawalSignAttemptSDKType {
  sender: string;
  permit_id: Uint8Array;
  signers: number[];
}
export interface MsgStartWithdrawalSignAttemptResponse {
  attemptJson: Uint8Array;
}
export interface MsgStartWithdrawalSignAttemptResponseSDKType {
  attempt_json: Uint8Array;
}
export interface MsgSubmitWithdrawalSignature {
  sender: string;
  permitId: Uint8Array;
  signedTx: Uint8Array;
}
export interface MsgSubmitWithdrawalSignatureSDKType {
  sender: string;
  permit_id: Uint8Array;
  signed_tx: Uint8Array;
}
export interface MsgSubmitWithdrawalSignatureResponse {
  signedJson: Uint8Array;
}
export interface MsgSubmitWithdrawalSignatureResponseSDKType {
  signed_json: Uint8Array;
}
export interface QueryWithdrawalPermitRequest {
  requestId: Uint8Array;
}
export interface QueryWithdrawalPermitRequestSDKType {
  request_id: Uint8Array;
}
export interface QueryWithdrawalPermitResponse {
  permitJson: Uint8Array;
}
export interface QueryWithdrawalPermitResponseSDKType {
  permit_json: Uint8Array;
}
export interface QueryWithdrawalSignAttemptRequest {
  permitId: Uint8Array;
}
export interface QueryWithdrawalSignAttemptRequestSDKType {
  permit_id: Uint8Array;
}
export interface QueryWithdrawalSignAttemptResponse {
  attemptJson: Uint8Array;
}
export interface QueryWithdrawalSignAttemptResponseSDKType {
  attempt_json: Uint8Array;
}
export interface QueryWithdrawalSignedRequest {
  permitId: Uint8Array;
}
export interface QueryWithdrawalSignedRequestSDKType {
  permit_id: Uint8Array;
}
export interface QueryWithdrawalSignedResponse {
  signedJson: Uint8Array;
}
export interface QueryWithdrawalSignedResponseSDKType {
  signed_json: Uint8Array;
}
/** SettleWithdrawalPayment carries a public inclusion proof for one permit. It is not a signing or replacement transaction. */

export interface MsgSettleWithdrawalPayment {
  sender: string;
  permitId: Uint8Array;
  rawTx: Uint8Array;
  blockHash: Uint8Array;
  txIndex: number;
  merkleSiblings: Uint8Array[];
}
/** SettleWithdrawalPayment carries a public inclusion proof for one permit. It is not a signing or replacement transaction. */

export interface MsgSettleWithdrawalPaymentSDKType {
  sender: string;
  permit_id: Uint8Array;
  raw_tx: Uint8Array;
  block_hash: Uint8Array;
  tx_index: number;
  merkle_siblings: Uint8Array[];
}
export interface MsgSettleWithdrawalPaymentResponse {
  includedOnly: boolean;
  displaced: boolean;
}
export interface MsgSettleWithdrawalPaymentResponseSDKType {
  included_only: boolean;
  displaced: boolean;
}
export interface QueryWithdrawalSettlementRequest {
  permitId: Uint8Array;
}
export interface QueryWithdrawalSettlementRequestSDKType {
  permit_id: Uint8Array;
}
export interface QueryWithdrawalSettlementResponse {
  phase: string;
  displaced: boolean;
}
export interface QueryWithdrawalSettlementResponseSDKType {
  phase: string;
  displaced: boolean;
}
/** QueryUserOperationReadinessRequest contains no transaction or private material. */

export interface QueryUserOperationReadinessRequest {}
/** QueryUserOperationReadinessRequest contains no transaction or private material. */

export interface QueryUserOperationReadinessRequestSDKType {}
/** QueryUserOperationReadinessResponse is a same-height precheck; execution remains authoritative. */

export interface QueryUserOperationReadinessResponse {
  chainId: string;
  height: Long;
  addressRootReady: boolean;
  addressRootReason: string;
  redemptionFenceReady: boolean;
  redemptionFenceReason: string;
  minimumDepositSat: Long;
}
/** QueryUserOperationReadinessResponse is a same-height precheck; execution remains authoritative. */

export interface QueryUserOperationReadinessResponseSDKType {
  chain_id: string;
  height: Long;
  address_root_ready: boolean;
  address_root_reason: string;
  redemption_fence_ready: boolean;
  redemption_fence_reason: string;
  minimum_deposit_sat: Long;
}

function createBaseParams(): Params {
  return {
    enabled: false,
    network: "",
    ruleVersion: 0,
    maxBatch: 0,
    maxRecords: 0,
    maxRollback: 0,
    evidence: undefined,
    admission: undefined,
    issuance: undefined,
    withdrawal: undefined
  };
}

export const Params = {
  encode(message: Params, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.enabled === true) {
      writer.uint32(8).bool(message.enabled);
    }

    if (message.network !== "") {
      writer.uint32(18).string(message.network);
    }

    if (message.ruleVersion !== 0) {
      writer.uint32(24).uint32(message.ruleVersion);
    }

    if (message.maxBatch !== 0) {
      writer.uint32(32).uint32(message.maxBatch);
    }

    if (message.maxRecords !== 0) {
      writer.uint32(40).uint32(message.maxRecords);
    }

    if (message.maxRollback !== 0) {
      writer.uint32(48).uint32(message.maxRollback);
    }

    if (message.evidence !== undefined) {
      EvidenceParams.encode(message.evidence, writer.uint32(58).fork()).ldelim();
    }

    if (message.admission !== undefined) {
      AdmissionParams.encode(message.admission, writer.uint32(66).fork()).ldelim();
    }

    if (message.issuance !== undefined) {
      IssuanceParams.encode(message.issuance, writer.uint32(74).fork()).ldelim();
    }

    if (message.withdrawal !== undefined) {
      WithdrawalParams.encode(message.withdrawal, writer.uint32(82).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): Params {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseParams();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.enabled = reader.bool();
          break;

        case 2:
          message.network = reader.string();
          break;

        case 3:
          message.ruleVersion = reader.uint32();
          break;

        case 4:
          message.maxBatch = reader.uint32();
          break;

        case 5:
          message.maxRecords = reader.uint32();
          break;

        case 6:
          message.maxRollback = reader.uint32();
          break;

        case 7:
          message.evidence = EvidenceParams.decode(reader, reader.uint32());
          break;

        case 8:
          message.admission = AdmissionParams.decode(reader, reader.uint32());
          break;

        case 9:
          message.issuance = IssuanceParams.decode(reader, reader.uint32());
          break;

        case 10:
          message.withdrawal = WithdrawalParams.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<Params>): Params {
    const message = createBaseParams();
    message.enabled = object.enabled ?? false;
    message.network = object.network ?? "";
    message.ruleVersion = object.ruleVersion ?? 0;
    message.maxBatch = object.maxBatch ?? 0;
    message.maxRecords = object.maxRecords ?? 0;
    message.maxRollback = object.maxRollback ?? 0;
    message.evidence = object.evidence !== undefined && object.evidence !== null ? EvidenceParams.fromPartial(object.evidence) : undefined;
    message.admission = object.admission !== undefined && object.admission !== null ? AdmissionParams.fromPartial(object.admission) : undefined;
    message.issuance = object.issuance !== undefined && object.issuance !== null ? IssuanceParams.fromPartial(object.issuance) : undefined;
    message.withdrawal = object.withdrawal !== undefined && object.withdrawal !== null ? WithdrawalParams.fromPartial(object.withdrawal) : undefined;
    return message;
  }

};

function createBaseIssuanceParams(): IssuanceParams {
  return {
    enabled: false,
    assetId: 0,
    denom: "",
    perOutputSat: Long.ZERO,
    perBlockSat: Long.ZERO,
    windowSat: Long.ZERO,
    windowBlocks: Long.UZERO,
    maxCredits: Long.UZERO,
    maxInputs: 0,
    maxOutputs: 0,
    maxFactRecords: Long.UZERO,
    maxFactBytes: Long.UZERO,
    maxPositions: 0,
    maxSpends: 0
  };
}

export const IssuanceParams = {
  encode(message: IssuanceParams, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.enabled === true) {
      writer.uint32(8).bool(message.enabled);
    }

    if (message.assetId !== 0) {
      writer.uint32(16).uint32(message.assetId);
    }

    if (message.denom !== "") {
      writer.uint32(26).string(message.denom);
    }

    if (!message.perOutputSat.isZero()) {
      writer.uint32(32).int64(message.perOutputSat);
    }

    if (!message.perBlockSat.isZero()) {
      writer.uint32(40).int64(message.perBlockSat);
    }

    if (!message.windowSat.isZero()) {
      writer.uint32(48).int64(message.windowSat);
    }

    if (!message.windowBlocks.isZero()) {
      writer.uint32(56).uint64(message.windowBlocks);
    }

    if (!message.maxCredits.isZero()) {
      writer.uint32(64).uint64(message.maxCredits);
    }

    if (message.maxInputs !== 0) {
      writer.uint32(72).uint32(message.maxInputs);
    }

    if (message.maxOutputs !== 0) {
      writer.uint32(80).uint32(message.maxOutputs);
    }

    if (!message.maxFactRecords.isZero()) {
      writer.uint32(88).uint64(message.maxFactRecords);
    }

    if (!message.maxFactBytes.isZero()) {
      writer.uint32(96).uint64(message.maxFactBytes);
    }

    if (message.maxPositions !== 0) {
      writer.uint32(104).uint32(message.maxPositions);
    }

    if (message.maxSpends !== 0) {
      writer.uint32(112).uint32(message.maxSpends);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): IssuanceParams {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseIssuanceParams();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.enabled = reader.bool();
          break;

        case 2:
          message.assetId = reader.uint32();
          break;

        case 3:
          message.denom = reader.string();
          break;

        case 4:
          message.perOutputSat = (reader.int64() as Long);
          break;

        case 5:
          message.perBlockSat = (reader.int64() as Long);
          break;

        case 6:
          message.windowSat = (reader.int64() as Long);
          break;

        case 7:
          message.windowBlocks = (reader.uint64() as Long);
          break;

        case 8:
          message.maxCredits = (reader.uint64() as Long);
          break;

        case 9:
          message.maxInputs = reader.uint32();
          break;

        case 10:
          message.maxOutputs = reader.uint32();
          break;

        case 11:
          message.maxFactRecords = (reader.uint64() as Long);
          break;

        case 12:
          message.maxFactBytes = (reader.uint64() as Long);
          break;

        case 13:
          message.maxPositions = reader.uint32();
          break;

        case 14:
          message.maxSpends = reader.uint32();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<IssuanceParams>): IssuanceParams {
    const message = createBaseIssuanceParams();
    message.enabled = object.enabled ?? false;
    message.assetId = object.assetId ?? 0;
    message.denom = object.denom ?? "";
    message.perOutputSat = object.perOutputSat !== undefined && object.perOutputSat !== null ? Long.fromValue(object.perOutputSat) : Long.ZERO;
    message.perBlockSat = object.perBlockSat !== undefined && object.perBlockSat !== null ? Long.fromValue(object.perBlockSat) : Long.ZERO;
    message.windowSat = object.windowSat !== undefined && object.windowSat !== null ? Long.fromValue(object.windowSat) : Long.ZERO;
    message.windowBlocks = object.windowBlocks !== undefined && object.windowBlocks !== null ? Long.fromValue(object.windowBlocks) : Long.UZERO;
    message.maxCredits = object.maxCredits !== undefined && object.maxCredits !== null ? Long.fromValue(object.maxCredits) : Long.UZERO;
    message.maxInputs = object.maxInputs ?? 0;
    message.maxOutputs = object.maxOutputs ?? 0;
    message.maxFactRecords = object.maxFactRecords !== undefined && object.maxFactRecords !== null ? Long.fromValue(object.maxFactRecords) : Long.UZERO;
    message.maxFactBytes = object.maxFactBytes !== undefined && object.maxFactBytes !== null ? Long.fromValue(object.maxFactBytes) : Long.UZERO;
    message.maxPositions = object.maxPositions ?? 0;
    message.maxSpends = object.maxSpends ?? 0;
    return message;
  }

};

function createBaseMsgCreditDeposit(): MsgCreditDeposit {
  return {
    sender: "",
    txRef: undefined,
    vout: 0,
    prevoutRefs: [],
    ruleVersion: 0
  };
}

export const MsgCreditDeposit = {
  encode(message: MsgCreditDeposit, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.sender !== "") {
      writer.uint32(10).string(message.sender);
    }

    if (message.txRef !== undefined) {
      TxEvidenceRef.encode(message.txRef, writer.uint32(18).fork()).ldelim();
    }

    if (message.vout !== 0) {
      writer.uint32(24).uint32(message.vout);
    }

    for (const v of message.prevoutRefs) {
      TxEvidenceRef.encode(v!, writer.uint32(34).fork()).ldelim();
    }

    if (message.ruleVersion !== 0) {
      writer.uint32(40).uint32(message.ruleVersion);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgCreditDeposit {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgCreditDeposit();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.sender = reader.string();
          break;

        case 2:
          message.txRef = TxEvidenceRef.decode(reader, reader.uint32());
          break;

        case 3:
          message.vout = reader.uint32();
          break;

        case 4:
          message.prevoutRefs.push(TxEvidenceRef.decode(reader, reader.uint32()));
          break;

        case 5:
          message.ruleVersion = reader.uint32();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgCreditDeposit>): MsgCreditDeposit {
    const message = createBaseMsgCreditDeposit();
    message.sender = object.sender ?? "";
    message.txRef = object.txRef !== undefined && object.txRef !== null ? TxEvidenceRef.fromPartial(object.txRef) : undefined;
    message.vout = object.vout ?? 0;
    message.prevoutRefs = object.prevoutRefs?.map(e => TxEvidenceRef.fromPartial(e)) || [];
    message.ruleVersion = object.ruleVersion ?? 0;
    return message;
  }

};

function createBaseCreditView(): CreditView {
  return {
    bitcoinGenesis: new Uint8Array(),
    txid: new Uint8Array(),
    vout: 0,
    recipient: "",
    amountSat: Long.UZERO,
    height: Long.UZERO,
    journalId: Long.UZERO,
    firstEvidence: undefined
  };
}

export const CreditView = {
  encode(message: CreditView, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.bitcoinGenesis.length !== 0) {
      writer.uint32(10).bytes(message.bitcoinGenesis);
    }

    if (message.txid.length !== 0) {
      writer.uint32(18).bytes(message.txid);
    }

    if (message.vout !== 0) {
      writer.uint32(24).uint32(message.vout);
    }

    if (message.recipient !== "") {
      writer.uint32(34).string(message.recipient);
    }

    if (!message.amountSat.isZero()) {
      writer.uint32(40).uint64(message.amountSat);
    }

    if (!message.height.isZero()) {
      writer.uint32(48).uint64(message.height);
    }

    if (!message.journalId.isZero()) {
      writer.uint32(56).uint64(message.journalId);
    }

    if (message.firstEvidence !== undefined) {
      TxEvidenceRef.encode(message.firstEvidence, writer.uint32(66).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): CreditView {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseCreditView();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.bitcoinGenesis = reader.bytes();
          break;

        case 2:
          message.txid = reader.bytes();
          break;

        case 3:
          message.vout = reader.uint32();
          break;

        case 4:
          message.recipient = reader.string();
          break;

        case 5:
          message.amountSat = (reader.uint64() as Long);
          break;

        case 6:
          message.height = (reader.uint64() as Long);
          break;

        case 7:
          message.journalId = (reader.uint64() as Long);
          break;

        case 8:
          message.firstEvidence = TxEvidenceRef.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<CreditView>): CreditView {
    const message = createBaseCreditView();
    message.bitcoinGenesis = object.bitcoinGenesis ?? new Uint8Array();
    message.txid = object.txid ?? new Uint8Array();
    message.vout = object.vout ?? 0;
    message.recipient = object.recipient ?? "";
    message.amountSat = object.amountSat !== undefined && object.amountSat !== null ? Long.fromValue(object.amountSat) : Long.UZERO;
    message.height = object.height !== undefined && object.height !== null ? Long.fromValue(object.height) : Long.UZERO;
    message.journalId = object.journalId !== undefined && object.journalId !== null ? Long.fromValue(object.journalId) : Long.UZERO;
    message.firstEvidence = object.firstEvidence !== undefined && object.firstEvidence !== null ? TxEvidenceRef.fromPartial(object.firstEvidence) : undefined;
    return message;
  }

};

function createBaseMsgCreditDepositResponse(): MsgCreditDepositResponse {
  return {
    credit: undefined,
    alreadyCredited: false
  };
}

export const MsgCreditDepositResponse = {
  encode(message: MsgCreditDepositResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.credit !== undefined) {
      CreditView.encode(message.credit, writer.uint32(10).fork()).ldelim();
    }

    if (message.alreadyCredited === true) {
      writer.uint32(16).bool(message.alreadyCredited);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgCreditDepositResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgCreditDepositResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.credit = CreditView.decode(reader, reader.uint32());
          break;

        case 2:
          message.alreadyCredited = reader.bool();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgCreditDepositResponse>): MsgCreditDepositResponse {
    const message = createBaseMsgCreditDepositResponse();
    message.credit = object.credit !== undefined && object.credit !== null ? CreditView.fromPartial(object.credit) : undefined;
    message.alreadyCredited = object.alreadyCredited ?? false;
    return message;
  }

};

function createBaseOutputClassification(): OutputClassification {
  return {
    vout: 0,
    amountSat: Long.UZERO,
    recipient: "",
    controlled: false,
    reasons: [],
    eligibleForCreditChecks: false
  };
}

export const OutputClassification = {
  encode(message: OutputClassification, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.vout !== 0) {
      writer.uint32(8).uint32(message.vout);
    }

    if (!message.amountSat.isZero()) {
      writer.uint32(16).uint64(message.amountSat);
    }

    if (message.recipient !== "") {
      writer.uint32(26).string(message.recipient);
    }

    if (message.controlled === true) {
      writer.uint32(32).bool(message.controlled);
    }

    for (const v of message.reasons) {
      writer.uint32(42).string(v!);
    }

    if (message.eligibleForCreditChecks === true) {
      writer.uint32(48).bool(message.eligibleForCreditChecks);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): OutputClassification {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseOutputClassification();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.vout = reader.uint32();
          break;

        case 2:
          message.amountSat = (reader.uint64() as Long);
          break;

        case 3:
          message.recipient = reader.string();
          break;

        case 4:
          message.controlled = reader.bool();
          break;

        case 5:
          message.reasons.push(reader.string());
          break;

        case 6:
          message.eligibleForCreditChecks = reader.bool();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<OutputClassification>): OutputClassification {
    const message = createBaseOutputClassification();
    message.vout = object.vout ?? 0;
    message.amountSat = object.amountSat !== undefined && object.amountSat !== null ? Long.fromValue(object.amountSat) : Long.UZERO;
    message.recipient = object.recipient ?? "";
    message.controlled = object.controlled ?? false;
    message.reasons = object.reasons?.map(e => e) || [];
    message.eligibleForCreditChecks = object.eligibleForCreditChecks ?? false;
    return message;
  }

};

function createBaseQueryDepositClassificationRequest(): QueryDepositClassificationRequest {
  return {
    txRef: undefined,
    prevoutRefs: []
  };
}

export const QueryDepositClassificationRequest = {
  encode(message: QueryDepositClassificationRequest, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.txRef !== undefined) {
      TxEvidenceRef.encode(message.txRef, writer.uint32(10).fork()).ldelim();
    }

    for (const v of message.prevoutRefs) {
      TxEvidenceRef.encode(v!, writer.uint32(18).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryDepositClassificationRequest {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryDepositClassificationRequest();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.txRef = TxEvidenceRef.decode(reader, reader.uint32());
          break;

        case 2:
          message.prevoutRefs.push(TxEvidenceRef.decode(reader, reader.uint32()));
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryDepositClassificationRequest>): QueryDepositClassificationRequest {
    const message = createBaseQueryDepositClassificationRequest();
    message.txRef = object.txRef !== undefined && object.txRef !== null ? TxEvidenceRef.fromPartial(object.txRef) : undefined;
    message.prevoutRefs = object.prevoutRefs?.map(e => TxEvidenceRef.fromPartial(e)) || [];
    return message;
  }

};

function createBaseQueryDepositClassificationResponse(): QueryDepositClassificationResponse {
  return {
    kind: "",
    outputs: [],
    feeKnown: false,
    feeSat: Long.UZERO,
    tip: undefined,
    ruleVersion: 0,
    verificationScope: ""
  };
}

export const QueryDepositClassificationResponse = {
  encode(message: QueryDepositClassificationResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.kind !== "") {
      writer.uint32(10).string(message.kind);
    }

    for (const v of message.outputs) {
      OutputClassification.encode(v!, writer.uint32(18).fork()).ldelim();
    }

    if (message.feeKnown === true) {
      writer.uint32(24).bool(message.feeKnown);
    }

    if (!message.feeSat.isZero()) {
      writer.uint32(32).uint64(message.feeSat);
    }

    if (message.tip !== undefined) {
      HeaderTip.encode(message.tip, writer.uint32(42).fork()).ldelim();
    }

    if (message.ruleVersion !== 0) {
      writer.uint32(48).uint32(message.ruleVersion);
    }

    if (message.verificationScope !== "") {
      writer.uint32(58).string(message.verificationScope);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryDepositClassificationResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryDepositClassificationResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.kind = reader.string();
          break;

        case 2:
          message.outputs.push(OutputClassification.decode(reader, reader.uint32()));
          break;

        case 3:
          message.feeKnown = reader.bool();
          break;

        case 4:
          message.feeSat = (reader.uint64() as Long);
          break;

        case 5:
          message.tip = HeaderTip.decode(reader, reader.uint32());
          break;

        case 6:
          message.ruleVersion = reader.uint32();
          break;

        case 7:
          message.verificationScope = reader.string();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryDepositClassificationResponse>): QueryDepositClassificationResponse {
    const message = createBaseQueryDepositClassificationResponse();
    message.kind = object.kind ?? "";
    message.outputs = object.outputs?.map(e => OutputClassification.fromPartial(e)) || [];
    message.feeKnown = object.feeKnown ?? false;
    message.feeSat = object.feeSat !== undefined && object.feeSat !== null ? Long.fromValue(object.feeSat) : Long.UZERO;
    message.tip = object.tip !== undefined && object.tip !== null ? HeaderTip.fromPartial(object.tip) : undefined;
    message.ruleVersion = object.ruleVersion ?? 0;
    message.verificationScope = object.verificationScope ?? "";
    return message;
  }

};

function createBaseQueryCreditRequest(): QueryCreditRequest {
  return {
    bitcoinGenesis: new Uint8Array(),
    txid: new Uint8Array(),
    vout: 0
  };
}

export const QueryCreditRequest = {
  encode(message: QueryCreditRequest, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.bitcoinGenesis.length !== 0) {
      writer.uint32(10).bytes(message.bitcoinGenesis);
    }

    if (message.txid.length !== 0) {
      writer.uint32(18).bytes(message.txid);
    }

    if (message.vout !== 0) {
      writer.uint32(24).uint32(message.vout);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryCreditRequest {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryCreditRequest();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.bitcoinGenesis = reader.bytes();
          break;

        case 2:
          message.txid = reader.bytes();
          break;

        case 3:
          message.vout = reader.uint32();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryCreditRequest>): QueryCreditRequest {
    const message = createBaseQueryCreditRequest();
    message.bitcoinGenesis = object.bitcoinGenesis ?? new Uint8Array();
    message.txid = object.txid ?? new Uint8Array();
    message.vout = object.vout ?? 0;
    return message;
  }

};

function createBaseQueryCreditResponse(): QueryCreditResponse {
  return {
    credit: undefined
  };
}

export const QueryCreditResponse = {
  encode(message: QueryCreditResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.credit !== undefined) {
      CreditView.encode(message.credit, writer.uint32(10).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryCreditResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryCreditResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.credit = CreditView.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryCreditResponse>): QueryCreditResponse {
    const message = createBaseQueryCreditResponse();
    message.credit = object.credit !== undefined && object.credit !== null ? CreditView.fromPartial(object.credit) : undefined;
    return message;
  }

};

function createBaseQueryReserveSummaryRequest(): QueryReserveSummaryRequest {
  return {};
}

export const QueryReserveSummaryRequest = {
  encode(_: QueryReserveSummaryRequest, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryReserveSummaryRequest {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryReserveSummaryRequest();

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

  fromPartial(_: DeepPartial<QueryReserveSummaryRequest>): QueryReserveSummaryRequest {
    const message = createBaseQueryReserveSummaryRequest();
    return message;
  }

};

function createBaseQueryReserveSummaryResponse(): QueryReserveSummaryResponse {
  return {
    reserveSat: Long.UZERO,
    supplySat: Long.UZERO,
    unissuedSat: Long.UZERO,
    deficitSat: Long.UZERO,
    paused: false,
    reconciling: false,
    reason: "",
    observedReserveStatus: "",
    tip: undefined,
    unissuedAvailableSat: Long.UZERO,
    unissuedRestrictedSat: Long.UZERO
  };
}

export const QueryReserveSummaryResponse = {
  encode(message: QueryReserveSummaryResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (!message.reserveSat.isZero()) {
      writer.uint32(8).uint64(message.reserveSat);
    }

    if (!message.supplySat.isZero()) {
      writer.uint32(16).uint64(message.supplySat);
    }

    if (!message.unissuedSat.isZero()) {
      writer.uint32(24).uint64(message.unissuedSat);
    }

    if (!message.deficitSat.isZero()) {
      writer.uint32(32).uint64(message.deficitSat);
    }

    if (message.paused === true) {
      writer.uint32(40).bool(message.paused);
    }

    if (message.reconciling === true) {
      writer.uint32(48).bool(message.reconciling);
    }

    if (message.reason !== "") {
      writer.uint32(58).string(message.reason);
    }

    if (message.observedReserveStatus !== "") {
      writer.uint32(66).string(message.observedReserveStatus);
    }

    if (message.tip !== undefined) {
      HeaderTip.encode(message.tip, writer.uint32(74).fork()).ldelim();
    }

    if (!message.unissuedAvailableSat.isZero()) {
      writer.uint32(80).uint64(message.unissuedAvailableSat);
    }

    if (!message.unissuedRestrictedSat.isZero()) {
      writer.uint32(88).uint64(message.unissuedRestrictedSat);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryReserveSummaryResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryReserveSummaryResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.reserveSat = (reader.uint64() as Long);
          break;

        case 2:
          message.supplySat = (reader.uint64() as Long);
          break;

        case 3:
          message.unissuedSat = (reader.uint64() as Long);
          break;

        case 4:
          message.deficitSat = (reader.uint64() as Long);
          break;

        case 5:
          message.paused = reader.bool();
          break;

        case 6:
          message.reconciling = reader.bool();
          break;

        case 7:
          message.reason = reader.string();
          break;

        case 8:
          message.observedReserveStatus = reader.string();
          break;

        case 9:
          message.tip = HeaderTip.decode(reader, reader.uint32());
          break;

        case 10:
          message.unissuedAvailableSat = (reader.uint64() as Long);
          break;

        case 11:
          message.unissuedRestrictedSat = (reader.uint64() as Long);
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryReserveSummaryResponse>): QueryReserveSummaryResponse {
    const message = createBaseQueryReserveSummaryResponse();
    message.reserveSat = object.reserveSat !== undefined && object.reserveSat !== null ? Long.fromValue(object.reserveSat) : Long.UZERO;
    message.supplySat = object.supplySat !== undefined && object.supplySat !== null ? Long.fromValue(object.supplySat) : Long.UZERO;
    message.unissuedSat = object.unissuedSat !== undefined && object.unissuedSat !== null ? Long.fromValue(object.unissuedSat) : Long.UZERO;
    message.deficitSat = object.deficitSat !== undefined && object.deficitSat !== null ? Long.fromValue(object.deficitSat) : Long.UZERO;
    message.paused = object.paused ?? false;
    message.reconciling = object.reconciling ?? false;
    message.reason = object.reason ?? "";
    message.observedReserveStatus = object.observedReserveStatus ?? "";
    message.tip = object.tip !== undefined && object.tip !== null ? HeaderTip.fromPartial(object.tip) : undefined;
    message.unissuedAvailableSat = object.unissuedAvailableSat !== undefined && object.unissuedAvailableSat !== null ? Long.fromValue(object.unissuedAvailableSat) : Long.UZERO;
    message.unissuedRestrictedSat = object.unissuedRestrictedSat !== undefined && object.unissuedRestrictedSat !== null ? Long.fromValue(object.unissuedRestrictedSat) : Long.UZERO;
    return message;
  }

};

function createBaseQuerySourceRequest(): QuerySourceRequest {
  return {
    bitcoinGenesis: new Uint8Array(),
    txid: new Uint8Array(),
    vout: 0
  };
}

export const QuerySourceRequest = {
  encode(message: QuerySourceRequest, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.bitcoinGenesis.length !== 0) {
      writer.uint32(10).bytes(message.bitcoinGenesis);
    }

    if (message.txid.length !== 0) {
      writer.uint32(18).bytes(message.txid);
    }

    if (message.vout !== 0) {
      writer.uint32(24).uint32(message.vout);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QuerySourceRequest {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQuerySourceRequest();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.bitcoinGenesis = reader.bytes();
          break;

        case 2:
          message.txid = reader.bytes();
          break;

        case 3:
          message.vout = reader.uint32();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QuerySourceRequest>): QuerySourceRequest {
    const message = createBaseQuerySourceRequest();
    message.bitcoinGenesis = object.bitcoinGenesis ?? new Uint8Array();
    message.txid = object.txid ?? new Uint8Array();
    message.vout = object.vout ?? 0;
    return message;
  }

};

function createBaseQuerySourceResponse(): QuerySourceResponse {
  return {
    amountSat: Long.UZERO,
    active: false,
    credited: false,
    restricted: false,
    reason: ""
  };
}

export const QuerySourceResponse = {
  encode(message: QuerySourceResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (!message.amountSat.isZero()) {
      writer.uint32(8).uint64(message.amountSat);
    }

    if (message.active === true) {
      writer.uint32(16).bool(message.active);
    }

    if (message.credited === true) {
      writer.uint32(24).bool(message.credited);
    }

    if (message.restricted === true) {
      writer.uint32(32).bool(message.restricted);
    }

    if (message.reason !== "") {
      writer.uint32(42).string(message.reason);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QuerySourceResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQuerySourceResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.amountSat = (reader.uint64() as Long);
          break;

        case 2:
          message.active = reader.bool();
          break;

        case 3:
          message.credited = reader.bool();
          break;

        case 4:
          message.restricted = reader.bool();
          break;

        case 5:
          message.reason = reader.string();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QuerySourceResponse>): QuerySourceResponse {
    const message = createBaseQuerySourceResponse();
    message.amountSat = object.amountSat !== undefined && object.amountSat !== null ? Long.fromValue(object.amountSat) : Long.UZERO;
    message.active = object.active ?? false;
    message.credited = object.credited ?? false;
    message.restricted = object.restricted ?? false;
    message.reason = object.reason ?? "";
    return message;
  }

};

function createBaseQueryJournalRequest(): QueryJournalRequest {
  return {
    afterId: Long.UZERO,
    limit: 0
  };
}

export const QueryJournalRequest = {
  encode(message: QueryJournalRequest, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (!message.afterId.isZero()) {
      writer.uint32(8).uint64(message.afterId);
    }

    if (message.limit !== 0) {
      writer.uint32(16).uint32(message.limit);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryJournalRequest {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryJournalRequest();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.afterId = (reader.uint64() as Long);
          break;

        case 2:
          message.limit = reader.uint32();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryJournalRequest>): QueryJournalRequest {
    const message = createBaseQueryJournalRequest();
    message.afterId = object.afterId !== undefined && object.afterId !== null ? Long.fromValue(object.afterId) : Long.UZERO;
    message.limit = object.limit ?? 0;
    return message;
  }

};

function createBaseJournalEntry(): JournalEntry {
  return {
    id: Long.UZERO,
    operation: "",
    txid: new Uint8Array(),
    vout: 0,
    amountSat: Long.UZERO,
    height: Long.UZERO
  };
}

export const JournalEntry = {
  encode(message: JournalEntry, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (!message.id.isZero()) {
      writer.uint32(8).uint64(message.id);
    }

    if (message.operation !== "") {
      writer.uint32(18).string(message.operation);
    }

    if (message.txid.length !== 0) {
      writer.uint32(26).bytes(message.txid);
    }

    if (message.vout !== 0) {
      writer.uint32(32).uint32(message.vout);
    }

    if (!message.amountSat.isZero()) {
      writer.uint32(40).uint64(message.amountSat);
    }

    if (!message.height.isZero()) {
      writer.uint32(48).uint64(message.height);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): JournalEntry {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseJournalEntry();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.id = (reader.uint64() as Long);
          break;

        case 2:
          message.operation = reader.string();
          break;

        case 3:
          message.txid = reader.bytes();
          break;

        case 4:
          message.vout = reader.uint32();
          break;

        case 5:
          message.amountSat = (reader.uint64() as Long);
          break;

        case 6:
          message.height = (reader.uint64() as Long);
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<JournalEntry>): JournalEntry {
    const message = createBaseJournalEntry();
    message.id = object.id !== undefined && object.id !== null ? Long.fromValue(object.id) : Long.UZERO;
    message.operation = object.operation ?? "";
    message.txid = object.txid ?? new Uint8Array();
    message.vout = object.vout ?? 0;
    message.amountSat = object.amountSat !== undefined && object.amountSat !== null ? Long.fromValue(object.amountSat) : Long.UZERO;
    message.height = object.height !== undefined && object.height !== null ? Long.fromValue(object.height) : Long.UZERO;
    return message;
  }

};

function createBaseQueryJournalResponse(): QueryJournalResponse {
  return {
    entries: [],
    nextId: Long.UZERO
  };
}

export const QueryJournalResponse = {
  encode(message: QueryJournalResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    for (const v of message.entries) {
      JournalEntry.encode(v!, writer.uint32(10).fork()).ldelim();
    }

    if (!message.nextId.isZero()) {
      writer.uint32(16).uint64(message.nextId);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryJournalResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryJournalResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.entries.push(JournalEntry.decode(reader, reader.uint32()));
          break;

        case 2:
          message.nextId = (reader.uint64() as Long);
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryJournalResponse>): QueryJournalResponse {
    const message = createBaseQueryJournalResponse();
    message.entries = object.entries?.map(e => JournalEntry.fromPartial(e)) || [];
    message.nextId = object.nextId !== undefined && object.nextId !== null ? Long.fromValue(object.nextId) : Long.UZERO;
    return message;
  }

};

function createBaseAdmissionParams(): AdmissionParams {
  return {
    maxProofs: 0,
    maxNeeds: 0,
    maxBlocks: 0,
    maxRawTxTotal: Long.UZERO
  };
}

export const AdmissionParams = {
  encode(message: AdmissionParams, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.maxProofs !== 0) {
      writer.uint32(8).uint32(message.maxProofs);
    }

    if (message.maxNeeds !== 0) {
      writer.uint32(16).uint32(message.maxNeeds);
    }

    if (message.maxBlocks !== 0) {
      writer.uint32(24).uint32(message.maxBlocks);
    }

    if (!message.maxRawTxTotal.isZero()) {
      writer.uint32(32).uint64(message.maxRawTxTotal);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): AdmissionParams {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseAdmissionParams();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.maxProofs = reader.uint32();
          break;

        case 2:
          message.maxNeeds = reader.uint32();
          break;

        case 3:
          message.maxBlocks = reader.uint32();
          break;

        case 4:
          message.maxRawTxTotal = (reader.uint64() as Long);
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<AdmissionParams>): AdmissionParams {
    const message = createBaseAdmissionParams();
    message.maxProofs = object.maxProofs ?? 0;
    message.maxNeeds = object.maxNeeds ?? 0;
    message.maxBlocks = object.maxBlocks ?? 0;
    message.maxRawTxTotal = object.maxRawTxTotal !== undefined && object.maxRawTxTotal !== null ? Long.fromValue(object.maxRawTxTotal) : Long.UZERO;
    return message;
  }

};

function createBaseHeaderTip(): HeaderTip {
  return {
    hash: new Uint8Array(),
    height: 0,
    revision: Long.UZERO,
    lastProgress: Long.ZERO
  };
}

export const HeaderTip = {
  encode(message: HeaderTip, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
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

  decode(input: _m0.Reader | Uint8Array, length?: number): HeaderTip {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseHeaderTip();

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

  fromPartial(object: DeepPartial<HeaderTip>): HeaderTip {
    const message = createBaseHeaderTip();
    message.hash = object.hash ?? new Uint8Array();
    message.height = object.height ?? 0;
    message.revision = object.revision !== undefined && object.revision !== null ? Long.fromValue(object.revision) : Long.UZERO;
    message.lastProgress = object.lastProgress !== undefined && object.lastProgress !== null ? Long.fromValue(object.lastProgress) : Long.ZERO;
    return message;
  }

};

function createBaseGenesisState(): GenesisState {
  return {
    params: undefined,
    headerSnapshot: new Uint8Array(),
    registry: undefined,
    evidence: undefined,
    issuanceSnapshot: new Uint8Array(),
    migrateLegacyFacts: false,
    tss: undefined,
    withdrawalSnapshot: new Uint8Array()
  };
}

export const GenesisState = {
  encode(message: GenesisState, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.params !== undefined) {
      Params.encode(message.params, writer.uint32(10).fork()).ldelim();
    }

    if (message.headerSnapshot.length !== 0) {
      writer.uint32(18).bytes(message.headerSnapshot);
    }

    if (message.registry !== undefined) {
      RegistryGenesis.encode(message.registry, writer.uint32(26).fork()).ldelim();
    }

    if (message.evidence !== undefined) {
      EvidenceGenesis.encode(message.evidence, writer.uint32(34).fork()).ldelim();
    }

    if (message.issuanceSnapshot.length !== 0) {
      writer.uint32(42).bytes(message.issuanceSnapshot);
    }

    if (message.migrateLegacyFacts === true) {
      writer.uint32(48).bool(message.migrateLegacyFacts);
    }

    if (message.tss !== undefined) {
      TSSGenesis.encode(message.tss, writer.uint32(58).fork()).ldelim();
    }

    if (message.withdrawalSnapshot.length !== 0) {
      writer.uint32(66).bytes(message.withdrawalSnapshot);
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
          message.params = Params.decode(reader, reader.uint32());
          break;

        case 2:
          message.headerSnapshot = reader.bytes();
          break;

        case 3:
          message.registry = RegistryGenesis.decode(reader, reader.uint32());
          break;

        case 4:
          message.evidence = EvidenceGenesis.decode(reader, reader.uint32());
          break;

        case 5:
          message.issuanceSnapshot = reader.bytes();
          break;

        case 6:
          message.migrateLegacyFacts = reader.bool();
          break;

        case 7:
          message.tss = TSSGenesis.decode(reader, reader.uint32());
          break;

        case 8:
          message.withdrawalSnapshot = reader.bytes();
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
    message.params = object.params !== undefined && object.params !== null ? Params.fromPartial(object.params) : undefined;
    message.headerSnapshot = object.headerSnapshot ?? new Uint8Array();
    message.registry = object.registry !== undefined && object.registry !== null ? RegistryGenesis.fromPartial(object.registry) : undefined;
    message.evidence = object.evidence !== undefined && object.evidence !== null ? EvidenceGenesis.fromPartial(object.evidence) : undefined;
    message.issuanceSnapshot = object.issuanceSnapshot ?? new Uint8Array();
    message.migrateLegacyFacts = object.migrateLegacyFacts ?? false;
    message.tss = object.tss !== undefined && object.tss !== null ? TSSGenesis.fromPartial(object.tss) : undefined;
    message.withdrawalSnapshot = object.withdrawalSnapshot ?? new Uint8Array();
    return message;
  }

};

function createBaseTSSCommittee(): TSSCommittee {
  return {
    version: Long.UZERO,
    walletId: new Uint8Array(),
    bitcoinGenesis: new Uint8Array(),
    algorithm: "",
    members: [],
    requiredSigners: 0,
    epoch: Long.UZERO,
    rootId: new Uint8Array(),
    status: ""
  };
}

export const TSSCommittee = {
  encode(message: TSSCommittee, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (!message.version.isZero()) {
      writer.uint32(8).uint64(message.version);
    }

    if (message.walletId.length !== 0) {
      writer.uint32(18).bytes(message.walletId);
    }

    if (message.bitcoinGenesis.length !== 0) {
      writer.uint32(26).bytes(message.bitcoinGenesis);
    }

    if (message.algorithm !== "") {
      writer.uint32(34).string(message.algorithm);
    }

    for (const v of message.members) {
      TSSMember.encode(v!, writer.uint32(42).fork()).ldelim();
    }

    if (message.requiredSigners !== 0) {
      writer.uint32(48).uint32(message.requiredSigners);
    }

    if (!message.epoch.isZero()) {
      writer.uint32(56).uint64(message.epoch);
    }

    if (message.rootId.length !== 0) {
      writer.uint32(66).bytes(message.rootId);
    }

    if (message.status !== "") {
      writer.uint32(74).string(message.status);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): TSSCommittee {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseTSSCommittee();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.version = (reader.uint64() as Long);
          break;

        case 2:
          message.walletId = reader.bytes();
          break;

        case 3:
          message.bitcoinGenesis = reader.bytes();
          break;

        case 4:
          message.algorithm = reader.string();
          break;

        case 5:
          message.members.push(TSSMember.decode(reader, reader.uint32()));
          break;

        case 6:
          message.requiredSigners = reader.uint32();
          break;

        case 7:
          message.epoch = (reader.uint64() as Long);
          break;

        case 8:
          message.rootId = reader.bytes();
          break;

        case 9:
          message.status = reader.string();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<TSSCommittee>): TSSCommittee {
    const message = createBaseTSSCommittee();
    message.version = object.version !== undefined && object.version !== null ? Long.fromValue(object.version) : Long.UZERO;
    message.walletId = object.walletId ?? new Uint8Array();
    message.bitcoinGenesis = object.bitcoinGenesis ?? new Uint8Array();
    message.algorithm = object.algorithm ?? "";
    message.members = object.members?.map(e => TSSMember.fromPartial(e)) || [];
    message.requiredSigners = object.requiredSigners ?? 0;
    message.epoch = object.epoch !== undefined && object.epoch !== null ? Long.fromValue(object.epoch) : Long.UZERO;
    message.rootId = object.rootId ?? new Uint8Array();
    message.status = object.status ?? "";
    return message;
  }

};

function createBaseTSSMember(): TSSMember {
  return {
    nodeId: "",
    slot: 0,
    peerId: "",
    identityPublic: new Uint8Array(),
    dkgAuthPublic: new Uint8Array(),
    addresses: [],
    dkgAuthSignature: new Uint8Array()
  };
}

export const TSSMember = {
  encode(message: TSSMember, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.nodeId !== "") {
      writer.uint32(10).string(message.nodeId);
    }

    if (message.slot !== 0) {
      writer.uint32(16).uint32(message.slot);
    }

    if (message.peerId !== "") {
      writer.uint32(26).string(message.peerId);
    }

    if (message.identityPublic.length !== 0) {
      writer.uint32(34).bytes(message.identityPublic);
    }

    if (message.dkgAuthPublic.length !== 0) {
      writer.uint32(42).bytes(message.dkgAuthPublic);
    }

    for (const v of message.addresses) {
      writer.uint32(50).string(v!);
    }

    if (message.dkgAuthSignature.length !== 0) {
      writer.uint32(58).bytes(message.dkgAuthSignature);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): TSSMember {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseTSSMember();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.nodeId = reader.string();
          break;

        case 2:
          message.slot = reader.uint32();
          break;

        case 3:
          message.peerId = reader.string();
          break;

        case 4:
          message.identityPublic = reader.bytes();
          break;

        case 5:
          message.dkgAuthPublic = reader.bytes();
          break;

        case 6:
          message.addresses.push(reader.string());
          break;

        case 7:
          message.dkgAuthSignature = reader.bytes();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<TSSMember>): TSSMember {
    const message = createBaseTSSMember();
    message.nodeId = object.nodeId ?? "";
    message.slot = object.slot ?? 0;
    message.peerId = object.peerId ?? "";
    message.identityPublic = object.identityPublic ?? new Uint8Array();
    message.dkgAuthPublic = object.dkgAuthPublic ?? new Uint8Array();
    message.addresses = object.addresses?.map(e => e) || [];
    message.dkgAuthSignature = object.dkgAuthSignature ?? new Uint8Array();
    return message;
  }

};

function createBaseTSSCeremony(): TSSCeremony {
  return {
    taskId: new Uint8Array(),
    sequence: Long.UZERO,
    attempt: Long.UZERO,
    sessionId: new Uint8Array(),
    walletId: new Uint8Array(),
    operation: "",
    oldVersion: Long.UZERO,
    next: undefined,
    manifest: new Uint8Array(),
    validFromHeight: Long.UZERO,
    validUntilHeight: Long.UZERO,
    status: "",
    activationCertificate: new Uint8Array(),
    priorTaskId: new Uint8Array(),
    recoveryFromHeight: Long.UZERO,
    recoveryUntilHeight: Long.UZERO,
    recoveryCertificate: new Uint8Array(),
    recoveryPriorStatus: ""
  };
}

export const TSSCeremony = {
  encode(message: TSSCeremony, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.taskId.length !== 0) {
      writer.uint32(10).bytes(message.taskId);
    }

    if (!message.sequence.isZero()) {
      writer.uint32(16).uint64(message.sequence);
    }

    if (!message.attempt.isZero()) {
      writer.uint32(24).uint64(message.attempt);
    }

    if (message.sessionId.length !== 0) {
      writer.uint32(34).bytes(message.sessionId);
    }

    if (message.walletId.length !== 0) {
      writer.uint32(42).bytes(message.walletId);
    }

    if (message.operation !== "") {
      writer.uint32(50).string(message.operation);
    }

    if (!message.oldVersion.isZero()) {
      writer.uint32(56).uint64(message.oldVersion);
    }

    if (message.next !== undefined) {
      TSSCommittee.encode(message.next, writer.uint32(66).fork()).ldelim();
    }

    if (message.manifest.length !== 0) {
      writer.uint32(74).bytes(message.manifest);
    }

    if (!message.validFromHeight.isZero()) {
      writer.uint32(80).uint64(message.validFromHeight);
    }

    if (!message.validUntilHeight.isZero()) {
      writer.uint32(88).uint64(message.validUntilHeight);
    }

    if (message.status !== "") {
      writer.uint32(98).string(message.status);
    }

    if (message.activationCertificate.length !== 0) {
      writer.uint32(106).bytes(message.activationCertificate);
    }

    if (message.priorTaskId.length !== 0) {
      writer.uint32(114).bytes(message.priorTaskId);
    }

    if (!message.recoveryFromHeight.isZero()) {
      writer.uint32(120).uint64(message.recoveryFromHeight);
    }

    if (!message.recoveryUntilHeight.isZero()) {
      writer.uint32(128).uint64(message.recoveryUntilHeight);
    }

    if (message.recoveryCertificate.length !== 0) {
      writer.uint32(138).bytes(message.recoveryCertificate);
    }

    if (message.recoveryPriorStatus !== "") {
      writer.uint32(146).string(message.recoveryPriorStatus);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): TSSCeremony {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseTSSCeremony();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.taskId = reader.bytes();
          break;

        case 2:
          message.sequence = (reader.uint64() as Long);
          break;

        case 3:
          message.attempt = (reader.uint64() as Long);
          break;

        case 4:
          message.sessionId = reader.bytes();
          break;

        case 5:
          message.walletId = reader.bytes();
          break;

        case 6:
          message.operation = reader.string();
          break;

        case 7:
          message.oldVersion = (reader.uint64() as Long);
          break;

        case 8:
          message.next = TSSCommittee.decode(reader, reader.uint32());
          break;

        case 9:
          message.manifest = reader.bytes();
          break;

        case 10:
          message.validFromHeight = (reader.uint64() as Long);
          break;

        case 11:
          message.validUntilHeight = (reader.uint64() as Long);
          break;

        case 12:
          message.status = reader.string();
          break;

        case 13:
          message.activationCertificate = reader.bytes();
          break;

        case 14:
          message.priorTaskId = reader.bytes();
          break;

        case 15:
          message.recoveryFromHeight = (reader.uint64() as Long);
          break;

        case 16:
          message.recoveryUntilHeight = (reader.uint64() as Long);
          break;

        case 17:
          message.recoveryCertificate = reader.bytes();
          break;

        case 18:
          message.recoveryPriorStatus = reader.string();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<TSSCeremony>): TSSCeremony {
    const message = createBaseTSSCeremony();
    message.taskId = object.taskId ?? new Uint8Array();
    message.sequence = object.sequence !== undefined && object.sequence !== null ? Long.fromValue(object.sequence) : Long.UZERO;
    message.attempt = object.attempt !== undefined && object.attempt !== null ? Long.fromValue(object.attempt) : Long.UZERO;
    message.sessionId = object.sessionId ?? new Uint8Array();
    message.walletId = object.walletId ?? new Uint8Array();
    message.operation = object.operation ?? "";
    message.oldVersion = object.oldVersion !== undefined && object.oldVersion !== null ? Long.fromValue(object.oldVersion) : Long.UZERO;
    message.next = object.next !== undefined && object.next !== null ? TSSCommittee.fromPartial(object.next) : undefined;
    message.manifest = object.manifest ?? new Uint8Array();
    message.validFromHeight = object.validFromHeight !== undefined && object.validFromHeight !== null ? Long.fromValue(object.validFromHeight) : Long.UZERO;
    message.validUntilHeight = object.validUntilHeight !== undefined && object.validUntilHeight !== null ? Long.fromValue(object.validUntilHeight) : Long.UZERO;
    message.status = object.status ?? "";
    message.activationCertificate = object.activationCertificate ?? new Uint8Array();
    message.priorTaskId = object.priorTaskId ?? new Uint8Array();
    message.recoveryFromHeight = object.recoveryFromHeight !== undefined && object.recoveryFromHeight !== null ? Long.fromValue(object.recoveryFromHeight) : Long.UZERO;
    message.recoveryUntilHeight = object.recoveryUntilHeight !== undefined && object.recoveryUntilHeight !== null ? Long.fromValue(object.recoveryUntilHeight) : Long.UZERO;
    message.recoveryCertificate = object.recoveryCertificate ?? new Uint8Array();
    message.recoveryPriorStatus = object.recoveryPriorStatus ?? "";
    return message;
  }

};

function createBaseTSSGenesis(): TSSGenesis {
  return {
    committees: [],
    tasks: [],
    lastSequence: Long.UZERO,
    publicSnapshot: new Uint8Array()
  };
}

export const TSSGenesis = {
  encode(message: TSSGenesis, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    for (const v of message.committees) {
      TSSCommittee.encode(v!, writer.uint32(10).fork()).ldelim();
    }

    for (const v of message.tasks) {
      TSSCeremony.encode(v!, writer.uint32(18).fork()).ldelim();
    }

    if (!message.lastSequence.isZero()) {
      writer.uint32(24).uint64(message.lastSequence);
    }

    if (message.publicSnapshot.length !== 0) {
      writer.uint32(34).bytes(message.publicSnapshot);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): TSSGenesis {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseTSSGenesis();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.committees.push(TSSCommittee.decode(reader, reader.uint32()));
          break;

        case 2:
          message.tasks.push(TSSCeremony.decode(reader, reader.uint32()));
          break;

        case 3:
          message.lastSequence = (reader.uint64() as Long);
          break;

        case 4:
          message.publicSnapshot = reader.bytes();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<TSSGenesis>): TSSGenesis {
    const message = createBaseTSSGenesis();
    message.committees = object.committees?.map(e => TSSCommittee.fromPartial(e)) || [];
    message.tasks = object.tasks?.map(e => TSSCeremony.fromPartial(e)) || [];
    message.lastSequence = object.lastSequence !== undefined && object.lastSequence !== null ? Long.fromValue(object.lastSequence) : Long.UZERO;
    message.publicSnapshot = object.publicSnapshot ?? new Uint8Array();
    return message;
  }

};

function createBaseMsgProposeTSSConfig(): MsgProposeTSSConfig {
  return {
    authority: "",
    committee: undefined,
    expectedVersion: Long.UZERO
  };
}

export const MsgProposeTSSConfig = {
  encode(message: MsgProposeTSSConfig, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.authority !== "") {
      writer.uint32(10).string(message.authority);
    }

    if (message.committee !== undefined) {
      TSSCommittee.encode(message.committee, writer.uint32(18).fork()).ldelim();
    }

    if (!message.expectedVersion.isZero()) {
      writer.uint32(24).uint64(message.expectedVersion);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgProposeTSSConfig {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgProposeTSSConfig();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.authority = reader.string();
          break;

        case 2:
          message.committee = TSSCommittee.decode(reader, reader.uint32());
          break;

        case 3:
          message.expectedVersion = (reader.uint64() as Long);
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgProposeTSSConfig>): MsgProposeTSSConfig {
    const message = createBaseMsgProposeTSSConfig();
    message.authority = object.authority ?? "";
    message.committee = object.committee !== undefined && object.committee !== null ? TSSCommittee.fromPartial(object.committee) : undefined;
    message.expectedVersion = object.expectedVersion !== undefined && object.expectedVersion !== null ? Long.fromValue(object.expectedVersion) : Long.UZERO;
    return message;
  }

};

function createBaseMsgProposeTSSConfigResponse(): MsgProposeTSSConfigResponse {
  return {};
}

export const MsgProposeTSSConfigResponse = {
  encode(_: MsgProposeTSSConfigResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgProposeTSSConfigResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgProposeTSSConfigResponse();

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

  fromPartial(_: DeepPartial<MsgProposeTSSConfigResponse>): MsgProposeTSSConfigResponse {
    const message = createBaseMsgProposeTSSConfigResponse();
    return message;
  }

};

function createBaseMsgAuthorizeTSSCeremony(): MsgAuthorizeTSSCeremony {
  return {
    authority: "",
    task: undefined
  };
}

export const MsgAuthorizeTSSCeremony = {
  encode(message: MsgAuthorizeTSSCeremony, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.authority !== "") {
      writer.uint32(10).string(message.authority);
    }

    if (message.task !== undefined) {
      TSSCeremony.encode(message.task, writer.uint32(18).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgAuthorizeTSSCeremony {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgAuthorizeTSSCeremony();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.authority = reader.string();
          break;

        case 2:
          message.task = TSSCeremony.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgAuthorizeTSSCeremony>): MsgAuthorizeTSSCeremony {
    const message = createBaseMsgAuthorizeTSSCeremony();
    message.authority = object.authority ?? "";
    message.task = object.task !== undefined && object.task !== null ? TSSCeremony.fromPartial(object.task) : undefined;
    return message;
  }

};

function createBaseMsgAuthorizeTSSCeremonyResponse(): MsgAuthorizeTSSCeremonyResponse {
  return {};
}

export const MsgAuthorizeTSSCeremonyResponse = {
  encode(_: MsgAuthorizeTSSCeremonyResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgAuthorizeTSSCeremonyResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgAuthorizeTSSCeremonyResponse();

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

  fromPartial(_: DeepPartial<MsgAuthorizeTSSCeremonyResponse>): MsgAuthorizeTSSCeremonyResponse {
    const message = createBaseMsgAuthorizeTSSCeremonyResponse();
    return message;
  }

};

function createBaseMsgSubmitTSSActivation(): MsgSubmitTSSActivation {
  return {
    sender: "",
    taskId: new Uint8Array(),
    certificate: new Uint8Array()
  };
}

export const MsgSubmitTSSActivation = {
  encode(message: MsgSubmitTSSActivation, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.sender !== "") {
      writer.uint32(10).string(message.sender);
    }

    if (message.taskId.length !== 0) {
      writer.uint32(18).bytes(message.taskId);
    }

    if (message.certificate.length !== 0) {
      writer.uint32(26).bytes(message.certificate);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgSubmitTSSActivation {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgSubmitTSSActivation();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.sender = reader.string();
          break;

        case 2:
          message.taskId = reader.bytes();
          break;

        case 3:
          message.certificate = reader.bytes();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgSubmitTSSActivation>): MsgSubmitTSSActivation {
    const message = createBaseMsgSubmitTSSActivation();
    message.sender = object.sender ?? "";
    message.taskId = object.taskId ?? new Uint8Array();
    message.certificate = object.certificate ?? new Uint8Array();
    return message;
  }

};

function createBaseMsgSubmitTSSActivationResponse(): MsgSubmitTSSActivationResponse {
  return {
    alreadyActive: false
  };
}

export const MsgSubmitTSSActivationResponse = {
  encode(message: MsgSubmitTSSActivationResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.alreadyActive === true) {
      writer.uint32(8).bool(message.alreadyActive);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgSubmitTSSActivationResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgSubmitTSSActivationResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.alreadyActive = reader.bool();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgSubmitTSSActivationResponse>): MsgSubmitTSSActivationResponse {
    const message = createBaseMsgSubmitTSSActivationResponse();
    message.alreadyActive = object.alreadyActive ?? false;
    return message;
  }

};

function createBaseMsgCancelTSSCeremony(): MsgCancelTSSCeremony {
  return {
    authority: "",
    taskId: new Uint8Array()
  };
}

export const MsgCancelTSSCeremony = {
  encode(message: MsgCancelTSSCeremony, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.authority !== "") {
      writer.uint32(10).string(message.authority);
    }

    if (message.taskId.length !== 0) {
      writer.uint32(18).bytes(message.taskId);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgCancelTSSCeremony {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgCancelTSSCeremony();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.authority = reader.string();
          break;

        case 2:
          message.taskId = reader.bytes();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgCancelTSSCeremony>): MsgCancelTSSCeremony {
    const message = createBaseMsgCancelTSSCeremony();
    message.authority = object.authority ?? "";
    message.taskId = object.taskId ?? new Uint8Array();
    return message;
  }

};

function createBaseMsgCancelTSSCeremonyResponse(): MsgCancelTSSCeremonyResponse {
  return {
    alreadyCancelled: false
  };
}

export const MsgCancelTSSCeremonyResponse = {
  encode(message: MsgCancelTSSCeremonyResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.alreadyCancelled === true) {
      writer.uint32(8).bool(message.alreadyCancelled);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgCancelTSSCeremonyResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgCancelTSSCeremonyResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.alreadyCancelled = reader.bool();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgCancelTSSCeremonyResponse>): MsgCancelTSSCeremonyResponse {
    const message = createBaseMsgCancelTSSCeremonyResponse();
    message.alreadyCancelled = object.alreadyCancelled ?? false;
    return message;
  }

};

function createBaseMsgAuthorizeTSSRecovery(): MsgAuthorizeTSSRecovery {
  return {
    authority: "",
    taskId: new Uint8Array(),
    originalCertificate: new Uint8Array(),
    validFromHeight: Long.UZERO,
    validUntilHeight: Long.UZERO
  };
}

export const MsgAuthorizeTSSRecovery = {
  encode(message: MsgAuthorizeTSSRecovery, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.authority !== "") {
      writer.uint32(10).string(message.authority);
    }

    if (message.taskId.length !== 0) {
      writer.uint32(18).bytes(message.taskId);
    }

    if (message.originalCertificate.length !== 0) {
      writer.uint32(26).bytes(message.originalCertificate);
    }

    if (!message.validFromHeight.isZero()) {
      writer.uint32(32).uint64(message.validFromHeight);
    }

    if (!message.validUntilHeight.isZero()) {
      writer.uint32(40).uint64(message.validUntilHeight);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgAuthorizeTSSRecovery {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgAuthorizeTSSRecovery();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.authority = reader.string();
          break;

        case 2:
          message.taskId = reader.bytes();
          break;

        case 3:
          message.originalCertificate = reader.bytes();
          break;

        case 4:
          message.validFromHeight = (reader.uint64() as Long);
          break;

        case 5:
          message.validUntilHeight = (reader.uint64() as Long);
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgAuthorizeTSSRecovery>): MsgAuthorizeTSSRecovery {
    const message = createBaseMsgAuthorizeTSSRecovery();
    message.authority = object.authority ?? "";
    message.taskId = object.taskId ?? new Uint8Array();
    message.originalCertificate = object.originalCertificate ?? new Uint8Array();
    message.validFromHeight = object.validFromHeight !== undefined && object.validFromHeight !== null ? Long.fromValue(object.validFromHeight) : Long.UZERO;
    message.validUntilHeight = object.validUntilHeight !== undefined && object.validUntilHeight !== null ? Long.fromValue(object.validUntilHeight) : Long.UZERO;
    return message;
  }

};

function createBaseMsgAuthorizeTSSRecoveryResponse(): MsgAuthorizeTSSRecoveryResponse {
  return {};
}

export const MsgAuthorizeTSSRecoveryResponse = {
  encode(_: MsgAuthorizeTSSRecoveryResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgAuthorizeTSSRecoveryResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgAuthorizeTSSRecoveryResponse();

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

  fromPartial(_: DeepPartial<MsgAuthorizeTSSRecoveryResponse>): MsgAuthorizeTSSRecoveryResponse {
    const message = createBaseMsgAuthorizeTSSRecoveryResponse();
    return message;
  }

};

function createBaseMsgSubmitHeaders(): MsgSubmitHeaders {
  return {
    sender: "",
    network: "",
    ruleVersion: 0,
    headers: []
  };
}

export const MsgSubmitHeaders = {
  encode(message: MsgSubmitHeaders, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.sender !== "") {
      writer.uint32(10).string(message.sender);
    }

    if (message.network !== "") {
      writer.uint32(18).string(message.network);
    }

    if (message.ruleVersion !== 0) {
      writer.uint32(24).uint32(message.ruleVersion);
    }

    for (const v of message.headers) {
      writer.uint32(34).bytes(v!);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgSubmitHeaders {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgSubmitHeaders();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.sender = reader.string();
          break;

        case 2:
          message.network = reader.string();
          break;

        case 3:
          message.ruleVersion = reader.uint32();
          break;

        case 4:
          message.headers.push(reader.bytes());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgSubmitHeaders>): MsgSubmitHeaders {
    const message = createBaseMsgSubmitHeaders();
    message.sender = object.sender ?? "";
    message.network = object.network ?? "";
    message.ruleVersion = object.ruleVersion ?? 0;
    message.headers = object.headers?.map(e => e) || [];
    return message;
  }

};

function createBaseMsgSubmitHeadersResponse(): MsgSubmitHeadersResponse {
  return {
    tip: undefined,
    selected: false,
    recoveryRequired: false,
    commonAncestor: new Uint8Array(),
    removed: [],
    added: []
  };
}

export const MsgSubmitHeadersResponse = {
  encode(message: MsgSubmitHeadersResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.tip !== undefined) {
      HeaderTip.encode(message.tip, writer.uint32(10).fork()).ldelim();
    }

    if (message.selected === true) {
      writer.uint32(16).bool(message.selected);
    }

    if (message.recoveryRequired === true) {
      writer.uint32(24).bool(message.recoveryRequired);
    }

    if (message.commonAncestor.length !== 0) {
      writer.uint32(34).bytes(message.commonAncestor);
    }

    for (const v of message.removed) {
      writer.uint32(42).bytes(v!);
    }

    for (const v of message.added) {
      writer.uint32(50).bytes(v!);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgSubmitHeadersResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgSubmitHeadersResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.tip = HeaderTip.decode(reader, reader.uint32());
          break;

        case 2:
          message.selected = reader.bool();
          break;

        case 3:
          message.recoveryRequired = reader.bool();
          break;

        case 4:
          message.commonAncestor = reader.bytes();
          break;

        case 5:
          message.removed.push(reader.bytes());
          break;

        case 6:
          message.added.push(reader.bytes());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgSubmitHeadersResponse>): MsgSubmitHeadersResponse {
    const message = createBaseMsgSubmitHeadersResponse();
    message.tip = object.tip !== undefined && object.tip !== null ? HeaderTip.fromPartial(object.tip) : undefined;
    message.selected = object.selected ?? false;
    message.recoveryRequired = object.recoveryRequired ?? false;
    message.commonAncestor = object.commonAncestor ?? new Uint8Array();
    message.removed = object.removed?.map(e => e) || [];
    message.added = object.added?.map(e => e) || [];
    return message;
  }

};

function createBaseQueryStatusRequest(): QueryStatusRequest {
  return {};
}

export const QueryStatusRequest = {
  encode(_: QueryStatusRequest, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryStatusRequest {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryStatusRequest();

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

  fromPartial(_: DeepPartial<QueryStatusRequest>): QueryStatusRequest {
    const message = createBaseQueryStatusRequest();
    return message;
  }

};

function createBaseQueryStatusResponse(): QueryStatusResponse {
  return {
    params: undefined,
    tip: undefined,
    ready: false,
    recoveryRequired: false,
    issuanceReady: false
  };
}

export const QueryStatusResponse = {
  encode(message: QueryStatusResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.params !== undefined) {
      Params.encode(message.params, writer.uint32(10).fork()).ldelim();
    }

    if (message.tip !== undefined) {
      HeaderTip.encode(message.tip, writer.uint32(18).fork()).ldelim();
    }

    if (message.ready === true) {
      writer.uint32(24).bool(message.ready);
    }

    if (message.recoveryRequired === true) {
      writer.uint32(32).bool(message.recoveryRequired);
    }

    if (message.issuanceReady === true) {
      writer.uint32(40).bool(message.issuanceReady);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryStatusResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryStatusResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.params = Params.decode(reader, reader.uint32());
          break;

        case 2:
          message.tip = HeaderTip.decode(reader, reader.uint32());
          break;

        case 3:
          message.ready = reader.bool();
          break;

        case 4:
          message.recoveryRequired = reader.bool();
          break;

        case 5:
          message.issuanceReady = reader.bool();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryStatusResponse>): QueryStatusResponse {
    const message = createBaseQueryStatusResponse();
    message.params = object.params !== undefined && object.params !== null ? Params.fromPartial(object.params) : undefined;
    message.tip = object.tip !== undefined && object.tip !== null ? HeaderTip.fromPartial(object.tip) : undefined;
    message.ready = object.ready ?? false;
    message.recoveryRequired = object.recoveryRequired ?? false;
    message.issuanceReady = object.issuanceReady ?? false;
    return message;
  }

};

function createBaseQueryHeaderRequest(): QueryHeaderRequest {
  return {
    hash: new Uint8Array()
  };
}

export const QueryHeaderRequest = {
  encode(message: QueryHeaderRequest, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.hash.length !== 0) {
      writer.uint32(10).bytes(message.hash);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryHeaderRequest {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryHeaderRequest();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.hash = reader.bytes();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryHeaderRequest>): QueryHeaderRequest {
    const message = createBaseQueryHeaderRequest();
    message.hash = object.hash ?? new Uint8Array();
    return message;
  }

};

function createBaseQueryHeaderResponse(): QueryHeaderResponse {
  return {
    header: new Uint8Array(),
    height: 0,
    cumulativeWork: new Uint8Array(),
    canonical: false,
    confirmations: 0,
    ready: false,
    revision: Long.UZERO
  };
}

export const QueryHeaderResponse = {
  encode(message: QueryHeaderResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.header.length !== 0) {
      writer.uint32(10).bytes(message.header);
    }

    if (message.height !== 0) {
      writer.uint32(16).uint32(message.height);
    }

    if (message.cumulativeWork.length !== 0) {
      writer.uint32(26).bytes(message.cumulativeWork);
    }

    if (message.canonical === true) {
      writer.uint32(32).bool(message.canonical);
    }

    if (message.confirmations !== 0) {
      writer.uint32(40).uint32(message.confirmations);
    }

    if (message.ready === true) {
      writer.uint32(48).bool(message.ready);
    }

    if (!message.revision.isZero()) {
      writer.uint32(56).uint64(message.revision);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryHeaderResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryHeaderResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.header = reader.bytes();
          break;

        case 2:
          message.height = reader.uint32();
          break;

        case 3:
          message.cumulativeWork = reader.bytes();
          break;

        case 4:
          message.canonical = reader.bool();
          break;

        case 5:
          message.confirmations = reader.uint32();
          break;

        case 6:
          message.ready = reader.bool();
          break;

        case 7:
          message.revision = (reader.uint64() as Long);
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryHeaderResponse>): QueryHeaderResponse {
    const message = createBaseQueryHeaderResponse();
    message.header = object.header ?? new Uint8Array();
    message.height = object.height ?? 0;
    message.cumulativeWork = object.cumulativeWork ?? new Uint8Array();
    message.canonical = object.canonical ?? false;
    message.confirmations = object.confirmations ?? 0;
    message.ready = object.ready ?? false;
    message.revision = object.revision !== undefined && object.revision !== null ? Long.fromValue(object.revision) : Long.UZERO;
    return message;
  }

};

function createBaseApprovedAddress(): ApprovedAddress {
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

export const ApprovedAddress = {
  encode(message: ApprovedAddress, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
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

  decode(input: _m0.Reader | Uint8Array, length?: number): ApprovedAddress {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseApprovedAddress();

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

  fromPartial(object: DeepPartial<ApprovedAddress>): ApprovedAddress {
    const message = createBaseApprovedAddress();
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

function createBaseRegistryConfig(): RegistryConfig {
  return {
    enabled: false,
    naxaChainId: "",
    network: "",
    bitcoinGenesis: new Uint8Array(),
    scanAnchor: undefined,
    generators: [],
    maxAddresses: 0,
    entries: [],
    controlScripts: []
  };
}

export const RegistryConfig = {
  encode(message: RegistryConfig, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.enabled === true) {
      writer.uint32(8).bool(message.enabled);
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

    if (message.scanAnchor !== undefined) {
      HeaderTip.encode(message.scanAnchor, writer.uint32(42).fork()).ldelim();
    }

    for (const v of message.generators) {
      writer.uint32(50).string(v!);
    }

    if (message.maxAddresses !== 0) {
      writer.uint32(56).uint32(message.maxAddresses);
    }

    for (const v of message.entries) {
      ApprovedAddress.encode(v!, writer.uint32(66).fork()).ldelim();
    }

    for (const v of message.controlScripts) {
      writer.uint32(74).bytes(v!);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): RegistryConfig {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseRegistryConfig();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.enabled = reader.bool();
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
          message.scanAnchor = HeaderTip.decode(reader, reader.uint32());
          break;

        case 6:
          message.generators.push(reader.string());
          break;

        case 7:
          message.maxAddresses = reader.uint32();
          break;

        case 8:
          message.entries.push(ApprovedAddress.decode(reader, reader.uint32()));
          break;

        case 9:
          message.controlScripts.push(reader.bytes());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<RegistryConfig>): RegistryConfig {
    const message = createBaseRegistryConfig();
    message.enabled = object.enabled ?? false;
    message.naxaChainId = object.naxaChainId ?? "";
    message.network = object.network ?? "";
    message.bitcoinGenesis = object.bitcoinGenesis ?? new Uint8Array();
    message.scanAnchor = object.scanAnchor !== undefined && object.scanAnchor !== null ? HeaderTip.fromPartial(object.scanAnchor) : undefined;
    message.generators = object.generators?.map(e => e) || [];
    message.maxAddresses = object.maxAddresses ?? 0;
    message.entries = object.entries?.map(e => ApprovedAddress.fromPartial(e)) || [];
    message.controlScripts = object.controlScripts?.map(e => e) || [];
    return message;
  }

};

function createBaseRegistryGenesis(): RegistryGenesis {
  return {
    config: undefined,
    snapshot: new Uint8Array(),
    derivedSnapshot: new Uint8Array()
  };
}

export const RegistryGenesis = {
  encode(message: RegistryGenesis, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.config !== undefined) {
      RegistryConfig.encode(message.config, writer.uint32(10).fork()).ldelim();
    }

    if (message.snapshot.length !== 0) {
      writer.uint32(18).bytes(message.snapshot);
    }

    if (message.derivedSnapshot.length !== 0) {
      writer.uint32(26).bytes(message.derivedSnapshot);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): RegistryGenesis {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseRegistryGenesis();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.config = RegistryConfig.decode(reader, reader.uint32());
          break;

        case 2:
          message.snapshot = reader.bytes();
          break;

        case 3:
          message.derivedSnapshot = reader.bytes();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<RegistryGenesis>): RegistryGenesis {
    const message = createBaseRegistryGenesis();
    message.config = object.config !== undefined && object.config !== null ? RegistryConfig.fromPartial(object.config) : undefined;
    message.snapshot = object.snapshot ?? new Uint8Array();
    message.derivedSnapshot = object.derivedSnapshot ?? new Uint8Array();
    return message;
  }

};

function createBaseMsgRequestDepositAddress(): MsgRequestDepositAddress {
  return {
    sender: "",
    network: "",
    ruleVersion: 0
  };
}

export const MsgRequestDepositAddress = {
  encode(message: MsgRequestDepositAddress, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.sender !== "") {
      writer.uint32(10).string(message.sender);
    }

    if (message.network !== "") {
      writer.uint32(18).string(message.network);
    }

    if (message.ruleVersion !== 0) {
      writer.uint32(24).uint32(message.ruleVersion);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgRequestDepositAddress {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgRequestDepositAddress();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.sender = reader.string();
          break;

        case 2:
          message.network = reader.string();
          break;

        case 3:
          message.ruleVersion = reader.uint32();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgRequestDepositAddress>): MsgRequestDepositAddress {
    const message = createBaseMsgRequestDepositAddress();
    message.sender = object.sender ?? "";
    message.network = object.network ?? "";
    message.ruleVersion = object.ruleVersion ?? 0;
    return message;
  }

};

function createBaseMsgFinalizeDepositAddress(): MsgFinalizeDepositAddress {
  return {
    sender: "",
    network: "",
    ruleVersion: 0,
    requestId: Long.UZERO,
    evidence: undefined
  };
}

export const MsgFinalizeDepositAddress = {
  encode(message: MsgFinalizeDepositAddress, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.sender !== "") {
      writer.uint32(10).string(message.sender);
    }

    if (message.network !== "") {
      writer.uint32(18).string(message.network);
    }

    if (message.ruleVersion !== 0) {
      writer.uint32(24).uint32(message.ruleVersion);
    }

    if (!message.requestId.isZero()) {
      writer.uint32(32).uint64(message.requestId);
    }

    if (message.evidence !== undefined) {
      ApprovedAddress.encode(message.evidence, writer.uint32(42).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgFinalizeDepositAddress {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgFinalizeDepositAddress();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.sender = reader.string();
          break;

        case 2:
          message.network = reader.string();
          break;

        case 3:
          message.ruleVersion = reader.uint32();
          break;

        case 4:
          message.requestId = (reader.uint64() as Long);
          break;

        case 5:
          message.evidence = ApprovedAddress.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgFinalizeDepositAddress>): MsgFinalizeDepositAddress {
    const message = createBaseMsgFinalizeDepositAddress();
    message.sender = object.sender ?? "";
    message.network = object.network ?? "";
    message.ruleVersion = object.ruleVersion ?? 0;
    message.requestId = object.requestId !== undefined && object.requestId !== null ? Long.fromValue(object.requestId) : Long.UZERO;
    message.evidence = object.evidence !== undefined && object.evidence !== null ? ApprovedAddress.fromPartial(object.evidence) : undefined;
    return message;
  }

};

function createBaseDepositAddressView(): DepositAddressView {
  return {
    status: "",
    requestId: Long.UZERO,
    registrationId: Long.UZERO,
    recipient: "",
    script: new Uint8Array(),
    displayAddress: "",
    custodyKeyId: "",
    derivationReference: "",
    generationReference: "",
    initialKeyEpoch: Long.UZERO,
    generationRuleVersion: 0,
    scanStartBlock: undefined,
    registryVersion: Long.UZERO,
    requestedHeight: Long.UZERO,
    requestedBlockId: new Uint8Array(),
    registeredHeight: Long.UZERO,
    registeredBlockId: new Uint8Array(),
    headReady: false,
    issuanceReady: false,
    network: "",
    bitcoinGenesis: new Uint8Array(),
    naxaChainId: "",
    scanAnchor: undefined,
    registryFormat: 0,
    allocationIndex: Long.UZERO,
    derivationPath: [],
    walletId: new Uint8Array(),
    rootId: new Uint8Array(),
    rootBindingDigest: new Uint8Array()
  };
}

export const DepositAddressView = {
  encode(message: DepositAddressView, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.status !== "") {
      writer.uint32(10).string(message.status);
    }

    if (!message.requestId.isZero()) {
      writer.uint32(16).uint64(message.requestId);
    }

    if (!message.registrationId.isZero()) {
      writer.uint32(24).uint64(message.registrationId);
    }

    if (message.recipient !== "") {
      writer.uint32(34).string(message.recipient);
    }

    if (message.script.length !== 0) {
      writer.uint32(42).bytes(message.script);
    }

    if (message.displayAddress !== "") {
      writer.uint32(50).string(message.displayAddress);
    }

    if (message.custodyKeyId !== "") {
      writer.uint32(58).string(message.custodyKeyId);
    }

    if (message.derivationReference !== "") {
      writer.uint32(66).string(message.derivationReference);
    }

    if (message.generationReference !== "") {
      writer.uint32(74).string(message.generationReference);
    }

    if (!message.initialKeyEpoch.isZero()) {
      writer.uint32(80).uint64(message.initialKeyEpoch);
    }

    if (message.generationRuleVersion !== 0) {
      writer.uint32(88).uint32(message.generationRuleVersion);
    }

    if (message.scanStartBlock !== undefined) {
      HeaderTip.encode(message.scanStartBlock, writer.uint32(250).fork()).ldelim();
    }

    if (!message.registryVersion.isZero()) {
      writer.uint32(104).uint64(message.registryVersion);
    }

    if (!message.requestedHeight.isZero()) {
      writer.uint32(112).uint64(message.requestedHeight);
    }

    if (message.requestedBlockId.length !== 0) {
      writer.uint32(122).bytes(message.requestedBlockId);
    }

    if (!message.registeredHeight.isZero()) {
      writer.uint32(128).uint64(message.registeredHeight);
    }

    if (message.registeredBlockId.length !== 0) {
      writer.uint32(138).bytes(message.registeredBlockId);
    }

    if (message.headReady === true) {
      writer.uint32(144).bool(message.headReady);
    }

    if (message.issuanceReady === true) {
      writer.uint32(160).bool(message.issuanceReady);
    }

    if (message.network !== "") {
      writer.uint32(170).string(message.network);
    }

    if (message.bitcoinGenesis.length !== 0) {
      writer.uint32(178).bytes(message.bitcoinGenesis);
    }

    if (message.naxaChainId !== "") {
      writer.uint32(186).string(message.naxaChainId);
    }

    if (message.scanAnchor !== undefined) {
      HeaderTip.encode(message.scanAnchor, writer.uint32(194).fork()).ldelim();
    }

    if (message.registryFormat !== 0) {
      writer.uint32(200).uint32(message.registryFormat);
    }

    if (!message.allocationIndex.isZero()) {
      writer.uint32(208).uint64(message.allocationIndex);
    }

    writer.uint32(218).fork();

    for (const v of message.derivationPath) {
      writer.uint32(v);
    }

    writer.ldelim();

    if (message.walletId.length !== 0) {
      writer.uint32(226).bytes(message.walletId);
    }

    if (message.rootId.length !== 0) {
      writer.uint32(234).bytes(message.rootId);
    }

    if (message.rootBindingDigest.length !== 0) {
      writer.uint32(242).bytes(message.rootBindingDigest);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): DepositAddressView {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseDepositAddressView();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.status = reader.string();
          break;

        case 2:
          message.requestId = (reader.uint64() as Long);
          break;

        case 3:
          message.registrationId = (reader.uint64() as Long);
          break;

        case 4:
          message.recipient = reader.string();
          break;

        case 5:
          message.script = reader.bytes();
          break;

        case 6:
          message.displayAddress = reader.string();
          break;

        case 7:
          message.custodyKeyId = reader.string();
          break;

        case 8:
          message.derivationReference = reader.string();
          break;

        case 9:
          message.generationReference = reader.string();
          break;

        case 10:
          message.initialKeyEpoch = (reader.uint64() as Long);
          break;

        case 11:
          message.generationRuleVersion = reader.uint32();
          break;

        case 31:
          message.scanStartBlock = HeaderTip.decode(reader, reader.uint32());
          break;

        case 13:
          message.registryVersion = (reader.uint64() as Long);
          break;

        case 14:
          message.requestedHeight = (reader.uint64() as Long);
          break;

        case 15:
          message.requestedBlockId = reader.bytes();
          break;

        case 16:
          message.registeredHeight = (reader.uint64() as Long);
          break;

        case 17:
          message.registeredBlockId = reader.bytes();
          break;

        case 18:
          message.headReady = reader.bool();
          break;

        case 20:
          message.issuanceReady = reader.bool();
          break;

        case 21:
          message.network = reader.string();
          break;

        case 22:
          message.bitcoinGenesis = reader.bytes();
          break;

        case 23:
          message.naxaChainId = reader.string();
          break;

        case 24:
          message.scanAnchor = HeaderTip.decode(reader, reader.uint32());
          break;

        case 25:
          message.registryFormat = reader.uint32();
          break;

        case 26:
          message.allocationIndex = (reader.uint64() as Long);
          break;

        case 27:
          if ((tag & 7) === 2) {
            const end2 = reader.uint32() + reader.pos;

            while (reader.pos < end2) {
              message.derivationPath.push(reader.uint32());
            }
          } else {
            message.derivationPath.push(reader.uint32());
          }

          break;

        case 28:
          message.walletId = reader.bytes();
          break;

        case 29:
          message.rootId = reader.bytes();
          break;

        case 30:
          message.rootBindingDigest = reader.bytes();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<DepositAddressView>): DepositAddressView {
    const message = createBaseDepositAddressView();
    message.status = object.status ?? "";
    message.requestId = object.requestId !== undefined && object.requestId !== null ? Long.fromValue(object.requestId) : Long.UZERO;
    message.registrationId = object.registrationId !== undefined && object.registrationId !== null ? Long.fromValue(object.registrationId) : Long.UZERO;
    message.recipient = object.recipient ?? "";
    message.script = object.script ?? new Uint8Array();
    message.displayAddress = object.displayAddress ?? "";
    message.custodyKeyId = object.custodyKeyId ?? "";
    message.derivationReference = object.derivationReference ?? "";
    message.generationReference = object.generationReference ?? "";
    message.initialKeyEpoch = object.initialKeyEpoch !== undefined && object.initialKeyEpoch !== null ? Long.fromValue(object.initialKeyEpoch) : Long.UZERO;
    message.generationRuleVersion = object.generationRuleVersion ?? 0;
    message.scanStartBlock = object.scanStartBlock !== undefined && object.scanStartBlock !== null ? HeaderTip.fromPartial(object.scanStartBlock) : undefined;
    message.registryVersion = object.registryVersion !== undefined && object.registryVersion !== null ? Long.fromValue(object.registryVersion) : Long.UZERO;
    message.requestedHeight = object.requestedHeight !== undefined && object.requestedHeight !== null ? Long.fromValue(object.requestedHeight) : Long.UZERO;
    message.requestedBlockId = object.requestedBlockId ?? new Uint8Array();
    message.registeredHeight = object.registeredHeight !== undefined && object.registeredHeight !== null ? Long.fromValue(object.registeredHeight) : Long.UZERO;
    message.registeredBlockId = object.registeredBlockId ?? new Uint8Array();
    message.headReady = object.headReady ?? false;
    message.issuanceReady = object.issuanceReady ?? false;
    message.network = object.network ?? "";
    message.bitcoinGenesis = object.bitcoinGenesis ?? new Uint8Array();
    message.naxaChainId = object.naxaChainId ?? "";
    message.scanAnchor = object.scanAnchor !== undefined && object.scanAnchor !== null ? HeaderTip.fromPartial(object.scanAnchor) : undefined;
    message.registryFormat = object.registryFormat ?? 0;
    message.allocationIndex = object.allocationIndex !== undefined && object.allocationIndex !== null ? Long.fromValue(object.allocationIndex) : Long.UZERO;
    message.derivationPath = object.derivationPath?.map(e => e) || [];
    message.walletId = object.walletId ?? new Uint8Array();
    message.rootId = object.rootId ?? new Uint8Array();
    message.rootBindingDigest = object.rootBindingDigest ?? new Uint8Array();
    return message;
  }

};

function createBaseMsgRequestDepositAddressResponse(): MsgRequestDepositAddressResponse {
  return {
    address: undefined,
    created: false
  };
}

export const MsgRequestDepositAddressResponse = {
  encode(message: MsgRequestDepositAddressResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.address !== undefined) {
      DepositAddressView.encode(message.address, writer.uint32(10).fork()).ldelim();
    }

    if (message.created === true) {
      writer.uint32(16).bool(message.created);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgRequestDepositAddressResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgRequestDepositAddressResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.address = DepositAddressView.decode(reader, reader.uint32());
          break;

        case 2:
          message.created = reader.bool();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgRequestDepositAddressResponse>): MsgRequestDepositAddressResponse {
    const message = createBaseMsgRequestDepositAddressResponse();
    message.address = object.address !== undefined && object.address !== null ? DepositAddressView.fromPartial(object.address) : undefined;
    message.created = object.created ?? false;
    return message;
  }

};

function createBaseMsgFinalizeDepositAddressResponse(): MsgFinalizeDepositAddressResponse {
  return {
    address: undefined,
    created: false
  };
}

export const MsgFinalizeDepositAddressResponse = {
  encode(message: MsgFinalizeDepositAddressResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.address !== undefined) {
      DepositAddressView.encode(message.address, writer.uint32(10).fork()).ldelim();
    }

    if (message.created === true) {
      writer.uint32(16).bool(message.created);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgFinalizeDepositAddressResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgFinalizeDepositAddressResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.address = DepositAddressView.decode(reader, reader.uint32());
          break;

        case 2:
          message.created = reader.bool();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgFinalizeDepositAddressResponse>): MsgFinalizeDepositAddressResponse {
    const message = createBaseMsgFinalizeDepositAddressResponse();
    message.address = object.address !== undefined && object.address !== null ? DepositAddressView.fromPartial(object.address) : undefined;
    message.created = object.created ?? false;
    return message;
  }

};

function createBaseQueryDepositAddressRequest(): QueryDepositAddressRequest {
  return {
    recipient: "",
    network: ""
  };
}

export const QueryDepositAddressRequest = {
  encode(message: QueryDepositAddressRequest, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.recipient !== "") {
      writer.uint32(10).string(message.recipient);
    }

    if (message.network !== "") {
      writer.uint32(18).string(message.network);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryDepositAddressRequest {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryDepositAddressRequest();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.recipient = reader.string();
          break;

        case 2:
          message.network = reader.string();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryDepositAddressRequest>): QueryDepositAddressRequest {
    const message = createBaseQueryDepositAddressRequest();
    message.recipient = object.recipient ?? "";
    message.network = object.network ?? "";
    return message;
  }

};

function createBaseQueryLookupScriptRequest(): QueryLookupScriptRequest {
  return {
    script: new Uint8Array(),
    network: "",
    snapshot: undefined
  };
}

export const QueryLookupScriptRequest = {
  encode(message: QueryLookupScriptRequest, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.script.length !== 0) {
      writer.uint32(10).bytes(message.script);
    }

    if (message.network !== "") {
      writer.uint32(18).string(message.network);
    }

    if (message.snapshot !== undefined) {
      RegistrySnapshotRef.encode(message.snapshot, writer.uint32(26).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryLookupScriptRequest {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryLookupScriptRequest();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.script = reader.bytes();
          break;

        case 2:
          message.network = reader.string();
          break;

        case 3:
          message.snapshot = RegistrySnapshotRef.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryLookupScriptRequest>): QueryLookupScriptRequest {
    const message = createBaseQueryLookupScriptRequest();
    message.script = object.script ?? new Uint8Array();
    message.network = object.network ?? "";
    message.snapshot = object.snapshot !== undefined && object.snapshot !== null ? RegistrySnapshotRef.fromPartial(object.snapshot) : undefined;
    return message;
  }

};

function createBaseQueryDepositAddressResponse(): QueryDepositAddressResponse {
  return {
    address: undefined
  };
}

export const QueryDepositAddressResponse = {
  encode(message: QueryDepositAddressResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.address !== undefined) {
      DepositAddressView.encode(message.address, writer.uint32(10).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryDepositAddressResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryDepositAddressResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.address = DepositAddressView.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryDepositAddressResponse>): QueryDepositAddressResponse {
    const message = createBaseQueryDepositAddressResponse();
    message.address = object.address !== undefined && object.address !== null ? DepositAddressView.fromPartial(object.address) : undefined;
    return message;
  }

};

function createBaseQueryLookupScriptResponse(): QueryLookupScriptResponse {
  return {
    address: undefined,
    snapshot: undefined
  };
}

export const QueryLookupScriptResponse = {
  encode(message: QueryLookupScriptResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.address !== undefined) {
      DepositAddressView.encode(message.address, writer.uint32(10).fork()).ldelim();
    }

    if (message.snapshot !== undefined) {
      RegistrySnapshotRef.encode(message.snapshot, writer.uint32(18).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryLookupScriptResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryLookupScriptResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.address = DepositAddressView.decode(reader, reader.uint32());
          break;

        case 2:
          message.snapshot = RegistrySnapshotRef.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryLookupScriptResponse>): QueryLookupScriptResponse {
    const message = createBaseQueryLookupScriptResponse();
    message.address = object.address !== undefined && object.address !== null ? DepositAddressView.fromPartial(object.address) : undefined;
    message.snapshot = object.snapshot !== undefined && object.snapshot !== null ? RegistrySnapshotRef.fromPartial(object.snapshot) : undefined;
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

function createBaseRegistrySnapshotRef(): RegistrySnapshotRef {
  return {
    naxaChainId: "",
    network: "",
    bitcoinGenesis: new Uint8Array(),
    naxaHeight: Long.UZERO,
    naxaBlockId: new Uint8Array(),
    registryVersion: Long.UZERO,
    snapshotDigest: new Uint8Array(),
    controlScriptDigest: new Uint8Array()
  };
}

export const RegistrySnapshotRef = {
  encode(message: RegistrySnapshotRef, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.naxaChainId !== "") {
      writer.uint32(10).string(message.naxaChainId);
    }

    if (message.network !== "") {
      writer.uint32(18).string(message.network);
    }

    if (message.bitcoinGenesis.length !== 0) {
      writer.uint32(26).bytes(message.bitcoinGenesis);
    }

    if (!message.naxaHeight.isZero()) {
      writer.uint32(32).uint64(message.naxaHeight);
    }

    if (message.naxaBlockId.length !== 0) {
      writer.uint32(42).bytes(message.naxaBlockId);
    }

    if (!message.registryVersion.isZero()) {
      writer.uint32(48).uint64(message.registryVersion);
    }

    if (message.snapshotDigest.length !== 0) {
      writer.uint32(58).bytes(message.snapshotDigest);
    }

    if (message.controlScriptDigest.length !== 0) {
      writer.uint32(66).bytes(message.controlScriptDigest);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): RegistrySnapshotRef {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseRegistrySnapshotRef();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.naxaChainId = reader.string();
          break;

        case 2:
          message.network = reader.string();
          break;

        case 3:
          message.bitcoinGenesis = reader.bytes();
          break;

        case 4:
          message.naxaHeight = (reader.uint64() as Long);
          break;

        case 5:
          message.naxaBlockId = reader.bytes();
          break;

        case 6:
          message.registryVersion = (reader.uint64() as Long);
          break;

        case 7:
          message.snapshotDigest = reader.bytes();
          break;

        case 8:
          message.controlScriptDigest = reader.bytes();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<RegistrySnapshotRef>): RegistrySnapshotRef {
    const message = createBaseRegistrySnapshotRef();
    message.naxaChainId = object.naxaChainId ?? "";
    message.network = object.network ?? "";
    message.bitcoinGenesis = object.bitcoinGenesis ?? new Uint8Array();
    message.naxaHeight = object.naxaHeight !== undefined && object.naxaHeight !== null ? Long.fromValue(object.naxaHeight) : Long.UZERO;
    message.naxaBlockId = object.naxaBlockId ?? new Uint8Array();
    message.registryVersion = object.registryVersion !== undefined && object.registryVersion !== null ? Long.fromValue(object.registryVersion) : Long.UZERO;
    message.snapshotDigest = object.snapshotDigest ?? new Uint8Array();
    message.controlScriptDigest = object.controlScriptDigest ?? new Uint8Array();
    return message;
  }

};

function createBaseQueryRegistrySnapshotRequest(): QueryRegistrySnapshotRequest {
  return {
    snapshot: undefined,
    pagination: undefined
  };
}

export const QueryRegistrySnapshotRequest = {
  encode(message: QueryRegistrySnapshotRequest, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.snapshot !== undefined) {
      RegistrySnapshotRef.encode(message.snapshot, writer.uint32(10).fork()).ldelim();
    }

    if (message.pagination !== undefined) {
      PageRequest.encode(message.pagination, writer.uint32(18).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryRegistrySnapshotRequest {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryRegistrySnapshotRequest();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.snapshot = RegistrySnapshotRef.decode(reader, reader.uint32());
          break;

        case 2:
          message.pagination = PageRequest.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryRegistrySnapshotRequest>): QueryRegistrySnapshotRequest {
    const message = createBaseQueryRegistrySnapshotRequest();
    message.snapshot = object.snapshot !== undefined && object.snapshot !== null ? RegistrySnapshotRef.fromPartial(object.snapshot) : undefined;
    message.pagination = object.pagination !== undefined && object.pagination !== null ? PageRequest.fromPartial(object.pagination) : undefined;
    return message;
  }

};

function createBaseQueryRegistrySnapshotResponse(): QueryRegistrySnapshotResponse {
  return {
    snapshot: undefined,
    addresses: [],
    controlScripts: [],
    scanAnchor: undefined,
    acceptedTip: undefined,
    headReady: false,
    issuanceReady: false,
    pagination: undefined
  };
}

export const QueryRegistrySnapshotResponse = {
  encode(message: QueryRegistrySnapshotResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.snapshot !== undefined) {
      RegistrySnapshotRef.encode(message.snapshot, writer.uint32(10).fork()).ldelim();
    }

    for (const v of message.addresses) {
      DepositAddressView.encode(v!, writer.uint32(18).fork()).ldelim();
    }

    for (const v of message.controlScripts) {
      writer.uint32(26).bytes(v!);
    }

    if (message.scanAnchor !== undefined) {
      HeaderTip.encode(message.scanAnchor, writer.uint32(34).fork()).ldelim();
    }

    if (message.acceptedTip !== undefined) {
      HeaderTip.encode(message.acceptedTip, writer.uint32(42).fork()).ldelim();
    }

    if (message.headReady === true) {
      writer.uint32(48).bool(message.headReady);
    }

    if (message.issuanceReady === true) {
      writer.uint32(56).bool(message.issuanceReady);
    }

    if (message.pagination !== undefined) {
      PageResponse.encode(message.pagination, writer.uint32(66).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryRegistrySnapshotResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryRegistrySnapshotResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.snapshot = RegistrySnapshotRef.decode(reader, reader.uint32());
          break;

        case 2:
          message.addresses.push(DepositAddressView.decode(reader, reader.uint32()));
          break;

        case 3:
          message.controlScripts.push(reader.bytes());
          break;

        case 4:
          message.scanAnchor = HeaderTip.decode(reader, reader.uint32());
          break;

        case 5:
          message.acceptedTip = HeaderTip.decode(reader, reader.uint32());
          break;

        case 6:
          message.headReady = reader.bool();
          break;

        case 7:
          message.issuanceReady = reader.bool();
          break;

        case 8:
          message.pagination = PageResponse.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryRegistrySnapshotResponse>): QueryRegistrySnapshotResponse {
    const message = createBaseQueryRegistrySnapshotResponse();
    message.snapshot = object.snapshot !== undefined && object.snapshot !== null ? RegistrySnapshotRef.fromPartial(object.snapshot) : undefined;
    message.addresses = object.addresses?.map(e => DepositAddressView.fromPartial(e)) || [];
    message.controlScripts = object.controlScripts?.map(e => e) || [];
    message.scanAnchor = object.scanAnchor !== undefined && object.scanAnchor !== null ? HeaderTip.fromPartial(object.scanAnchor) : undefined;
    message.acceptedTip = object.acceptedTip !== undefined && object.acceptedTip !== null ? HeaderTip.fromPartial(object.acceptedTip) : undefined;
    message.headReady = object.headReady ?? false;
    message.issuanceReady = object.issuanceReady ?? false;
    message.pagination = object.pagination !== undefined && object.pagination !== null ? PageResponse.fromPartial(object.pagination) : undefined;
    return message;
  }

};

function createBaseQueryRegistryChangesRequest(): QueryRegistryChangesRequest {
  return {
    snapshot: undefined,
    afterVersion: Long.UZERO,
    toVersion: Long.UZERO,
    pagination: undefined
  };
}

export const QueryRegistryChangesRequest = {
  encode(message: QueryRegistryChangesRequest, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.snapshot !== undefined) {
      RegistrySnapshotRef.encode(message.snapshot, writer.uint32(10).fork()).ldelim();
    }

    if (!message.afterVersion.isZero()) {
      writer.uint32(16).uint64(message.afterVersion);
    }

    if (!message.toVersion.isZero()) {
      writer.uint32(24).uint64(message.toVersion);
    }

    if (message.pagination !== undefined) {
      PageRequest.encode(message.pagination, writer.uint32(34).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryRegistryChangesRequest {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryRegistryChangesRequest();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.snapshot = RegistrySnapshotRef.decode(reader, reader.uint32());
          break;

        case 2:
          message.afterVersion = (reader.uint64() as Long);
          break;

        case 3:
          message.toVersion = (reader.uint64() as Long);
          break;

        case 4:
          message.pagination = PageRequest.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryRegistryChangesRequest>): QueryRegistryChangesRequest {
    const message = createBaseQueryRegistryChangesRequest();
    message.snapshot = object.snapshot !== undefined && object.snapshot !== null ? RegistrySnapshotRef.fromPartial(object.snapshot) : undefined;
    message.afterVersion = object.afterVersion !== undefined && object.afterVersion !== null ? Long.fromValue(object.afterVersion) : Long.UZERO;
    message.toVersion = object.toVersion !== undefined && object.toVersion !== null ? Long.fromValue(object.toVersion) : Long.UZERO;
    message.pagination = object.pagination !== undefined && object.pagination !== null ? PageRequest.fromPartial(object.pagination) : undefined;
    return message;
  }

};

function createBaseQueryRegistryChangesResponse(): QueryRegistryChangesResponse {
  return {
    snapshot: undefined,
    addresses: [],
    afterVersion: Long.UZERO,
    toVersion: Long.UZERO,
    pagination: undefined
  };
}

export const QueryRegistryChangesResponse = {
  encode(message: QueryRegistryChangesResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.snapshot !== undefined) {
      RegistrySnapshotRef.encode(message.snapshot, writer.uint32(10).fork()).ldelim();
    }

    for (const v of message.addresses) {
      DepositAddressView.encode(v!, writer.uint32(18).fork()).ldelim();
    }

    if (!message.afterVersion.isZero()) {
      writer.uint32(24).uint64(message.afterVersion);
    }

    if (!message.toVersion.isZero()) {
      writer.uint32(32).uint64(message.toVersion);
    }

    if (message.pagination !== undefined) {
      PageResponse.encode(message.pagination, writer.uint32(42).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryRegistryChangesResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryRegistryChangesResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.snapshot = RegistrySnapshotRef.decode(reader, reader.uint32());
          break;

        case 2:
          message.addresses.push(DepositAddressView.decode(reader, reader.uint32()));
          break;

        case 3:
          message.afterVersion = (reader.uint64() as Long);
          break;

        case 4:
          message.toVersion = (reader.uint64() as Long);
          break;

        case 5:
          message.pagination = PageResponse.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryRegistryChangesResponse>): QueryRegistryChangesResponse {
    const message = createBaseQueryRegistryChangesResponse();
    message.snapshot = object.snapshot !== undefined && object.snapshot !== null ? RegistrySnapshotRef.fromPartial(object.snapshot) : undefined;
    message.addresses = object.addresses?.map(e => DepositAddressView.fromPartial(e)) || [];
    message.afterVersion = object.afterVersion !== undefined && object.afterVersion !== null ? Long.fromValue(object.afterVersion) : Long.UZERO;
    message.toVersion = object.toVersion !== undefined && object.toVersion !== null ? Long.fromValue(object.toVersion) : Long.UZERO;
    message.pagination = object.pagination !== undefined && object.pagination !== null ? PageResponse.fromPartial(object.pagination) : undefined;
    return message;
  }

};

function createBaseEvidenceParams(): EvidenceParams {
  return {
    enabled: false,
    confirmationDepth: 0,
    maxRecords: Long.UZERO,
    maxBytes: Long.UZERO,
    maxPositionRefs: 0
  };
}

export const EvidenceParams = {
  encode(message: EvidenceParams, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.enabled === true) {
      writer.uint32(8).bool(message.enabled);
    }

    if (message.confirmationDepth !== 0) {
      writer.uint32(16).uint32(message.confirmationDepth);
    }

    if (!message.maxRecords.isZero()) {
      writer.uint32(24).uint64(message.maxRecords);
    }

    if (!message.maxBytes.isZero()) {
      writer.uint32(32).uint64(message.maxBytes);
    }

    if (message.maxPositionRefs !== 0) {
      writer.uint32(40).uint32(message.maxPositionRefs);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): EvidenceParams {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseEvidenceParams();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.enabled = reader.bool();
          break;

        case 2:
          message.confirmationDepth = reader.uint32();
          break;

        case 3:
          message.maxRecords = (reader.uint64() as Long);
          break;

        case 4:
          message.maxBytes = (reader.uint64() as Long);
          break;

        case 5:
          message.maxPositionRefs = reader.uint32();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<EvidenceParams>): EvidenceParams {
    const message = createBaseEvidenceParams();
    message.enabled = object.enabled ?? false;
    message.confirmationDepth = object.confirmationDepth ?? 0;
    message.maxRecords = object.maxRecords !== undefined && object.maxRecords !== null ? Long.fromValue(object.maxRecords) : Long.UZERO;
    message.maxBytes = object.maxBytes !== undefined && object.maxBytes !== null ? Long.fromValue(object.maxBytes) : Long.UZERO;
    message.maxPositionRefs = object.maxPositionRefs ?? 0;
    return message;
  }

};

function createBaseEvidenceGenesis(): EvidenceGenesis {
  return {
    snapshot: new Uint8Array(),
    migrateLegacy: false
  };
}

export const EvidenceGenesis = {
  encode(message: EvidenceGenesis, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.snapshot.length !== 0) {
      writer.uint32(10).bytes(message.snapshot);
    }

    if (message.migrateLegacy === true) {
      writer.uint32(16).bool(message.migrateLegacy);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): EvidenceGenesis {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseEvidenceGenesis();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.snapshot = reader.bytes();
          break;

        case 2:
          message.migrateLegacy = reader.bool();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<EvidenceGenesis>): EvidenceGenesis {
    const message = createBaseEvidenceGenesis();
    message.snapshot = object.snapshot ?? new Uint8Array();
    message.migrateLegacy = object.migrateLegacy ?? false;
    return message;
  }

};

function createBaseTxEvidenceRef(): TxEvidenceRef {
  return {
    bitcoinGenesis: new Uint8Array(),
    blockHash: new Uint8Array(),
    txIndex: 0,
    txid: new Uint8Array()
  };
}

export const TxEvidenceRef = {
  encode(message: TxEvidenceRef, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.bitcoinGenesis.length !== 0) {
      writer.uint32(10).bytes(message.bitcoinGenesis);
    }

    if (message.blockHash.length !== 0) {
      writer.uint32(18).bytes(message.blockHash);
    }

    if (message.txIndex !== 0) {
      writer.uint32(24).uint32(message.txIndex);
    }

    if (message.txid.length !== 0) {
      writer.uint32(34).bytes(message.txid);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): TxEvidenceRef {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseTxEvidenceRef();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.bitcoinGenesis = reader.bytes();
          break;

        case 2:
          message.blockHash = reader.bytes();
          break;

        case 3:
          message.txIndex = reader.uint32();
          break;

        case 4:
          message.txid = reader.bytes();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<TxEvidenceRef>): TxEvidenceRef {
    const message = createBaseTxEvidenceRef();
    message.bitcoinGenesis = object.bitcoinGenesis ?? new Uint8Array();
    message.blockHash = object.blockHash ?? new Uint8Array();
    message.txIndex = object.txIndex ?? 0;
    message.txid = object.txid ?? new Uint8Array();
    return message;
  }

};

function createBaseMsgSubmitTxEvidence(): MsgSubmitTxEvidence {
  return {
    sender: "",
    network: "",
    ruleVersion: 0,
    bitcoinGenesis: new Uint8Array(),
    blockHash: new Uint8Array(),
    txIndex: 0,
    rawTx: new Uint8Array(),
    merkleSiblings: []
  };
}

export const MsgSubmitTxEvidence = {
  encode(message: MsgSubmitTxEvidence, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.sender !== "") {
      writer.uint32(10).string(message.sender);
    }

    if (message.network !== "") {
      writer.uint32(18).string(message.network);
    }

    if (message.ruleVersion !== 0) {
      writer.uint32(24).uint32(message.ruleVersion);
    }

    if (message.bitcoinGenesis.length !== 0) {
      writer.uint32(34).bytes(message.bitcoinGenesis);
    }

    if (message.blockHash.length !== 0) {
      writer.uint32(42).bytes(message.blockHash);
    }

    if (message.txIndex !== 0) {
      writer.uint32(48).uint32(message.txIndex);
    }

    if (message.rawTx.length !== 0) {
      writer.uint32(58).bytes(message.rawTx);
    }

    for (const v of message.merkleSiblings) {
      writer.uint32(66).bytes(v!);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgSubmitTxEvidence {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgSubmitTxEvidence();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.sender = reader.string();
          break;

        case 2:
          message.network = reader.string();
          break;

        case 3:
          message.ruleVersion = reader.uint32();
          break;

        case 4:
          message.bitcoinGenesis = reader.bytes();
          break;

        case 5:
          message.blockHash = reader.bytes();
          break;

        case 6:
          message.txIndex = reader.uint32();
          break;

        case 7:
          message.rawTx = reader.bytes();
          break;

        case 8:
          message.merkleSiblings.push(reader.bytes());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgSubmitTxEvidence>): MsgSubmitTxEvidence {
    const message = createBaseMsgSubmitTxEvidence();
    message.sender = object.sender ?? "";
    message.network = object.network ?? "";
    message.ruleVersion = object.ruleVersion ?? 0;
    message.bitcoinGenesis = object.bitcoinGenesis ?? new Uint8Array();
    message.blockHash = object.blockHash ?? new Uint8Array();
    message.txIndex = object.txIndex ?? 0;
    message.rawTx = object.rawTx ?? new Uint8Array();
    message.merkleSiblings = object.merkleSiblings?.map(e => e) || [];
    return message;
  }

};

function createBaseTxEvidenceView(): TxEvidenceView {
  return {
    ref: undefined,
    rawTx: new Uint8Array(),
    merkleSiblings: [],
    inclusionHeight: 0,
    headerReady: false,
    canonical: false,
    confirmations: Long.UZERO,
    confirmed: false,
    positionBinding: "",
    issuanceReady: false,
    verificationScope: ""
  };
}

export const TxEvidenceView = {
  encode(message: TxEvidenceView, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.ref !== undefined) {
      TxEvidenceRef.encode(message.ref, writer.uint32(10).fork()).ldelim();
    }

    if (message.rawTx.length !== 0) {
      writer.uint32(18).bytes(message.rawTx);
    }

    for (const v of message.merkleSiblings) {
      writer.uint32(26).bytes(v!);
    }

    if (message.inclusionHeight !== 0) {
      writer.uint32(32).uint32(message.inclusionHeight);
    }

    if (message.headerReady === true) {
      writer.uint32(40).bool(message.headerReady);
    }

    if (message.canonical === true) {
      writer.uint32(48).bool(message.canonical);
    }

    if (!message.confirmations.isZero()) {
      writer.uint32(56).uint64(message.confirmations);
    }

    if (message.confirmed === true) {
      writer.uint32(64).bool(message.confirmed);
    }

    if (message.positionBinding !== "") {
      writer.uint32(74).string(message.positionBinding);
    }

    if (message.issuanceReady === true) {
      writer.uint32(80).bool(message.issuanceReady);
    }

    if (message.verificationScope !== "") {
      writer.uint32(90).string(message.verificationScope);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): TxEvidenceView {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseTxEvidenceView();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.ref = TxEvidenceRef.decode(reader, reader.uint32());
          break;

        case 2:
          message.rawTx = reader.bytes();
          break;

        case 3:
          message.merkleSiblings.push(reader.bytes());
          break;

        case 4:
          message.inclusionHeight = reader.uint32();
          break;

        case 5:
          message.headerReady = reader.bool();
          break;

        case 6:
          message.canonical = reader.bool();
          break;

        case 7:
          message.confirmations = (reader.uint64() as Long);
          break;

        case 8:
          message.confirmed = reader.bool();
          break;

        case 9:
          message.positionBinding = reader.string();
          break;

        case 10:
          message.issuanceReady = reader.bool();
          break;

        case 11:
          message.verificationScope = reader.string();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<TxEvidenceView>): TxEvidenceView {
    const message = createBaseTxEvidenceView();
    message.ref = object.ref !== undefined && object.ref !== null ? TxEvidenceRef.fromPartial(object.ref) : undefined;
    message.rawTx = object.rawTx ?? new Uint8Array();
    message.merkleSiblings = object.merkleSiblings?.map(e => e) || [];
    message.inclusionHeight = object.inclusionHeight ?? 0;
    message.headerReady = object.headerReady ?? false;
    message.canonical = object.canonical ?? false;
    message.confirmations = object.confirmations !== undefined && object.confirmations !== null ? Long.fromValue(object.confirmations) : Long.UZERO;
    message.confirmed = object.confirmed ?? false;
    message.positionBinding = object.positionBinding ?? "";
    message.issuanceReady = object.issuanceReady ?? false;
    message.verificationScope = object.verificationScope ?? "";
    return message;
  }

};

function createBaseMsgSubmitTxEvidenceResponse(): MsgSubmitTxEvidenceResponse {
  return {
    evidence: undefined,
    duplicate: false
  };
}

export const MsgSubmitTxEvidenceResponse = {
  encode(message: MsgSubmitTxEvidenceResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.evidence !== undefined) {
      TxEvidenceView.encode(message.evidence, writer.uint32(10).fork()).ldelim();
    }

    if (message.duplicate === true) {
      writer.uint32(16).bool(message.duplicate);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgSubmitTxEvidenceResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgSubmitTxEvidenceResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.evidence = TxEvidenceView.decode(reader, reader.uint32());
          break;

        case 2:
          message.duplicate = reader.bool();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgSubmitTxEvidenceResponse>): MsgSubmitTxEvidenceResponse {
    const message = createBaseMsgSubmitTxEvidenceResponse();
    message.evidence = object.evidence !== undefined && object.evidence !== null ? TxEvidenceView.fromPartial(object.evidence) : undefined;
    message.duplicate = object.duplicate ?? false;
    return message;
  }

};

function createBaseQueryTxEvidenceRequest(): QueryTxEvidenceRequest {
  return {
    network: "",
    ref: undefined
  };
}

export const QueryTxEvidenceRequest = {
  encode(message: QueryTxEvidenceRequest, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.network !== "") {
      writer.uint32(10).string(message.network);
    }

    if (message.ref !== undefined) {
      TxEvidenceRef.encode(message.ref, writer.uint32(18).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryTxEvidenceRequest {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryTxEvidenceRequest();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.network = reader.string();
          break;

        case 2:
          message.ref = TxEvidenceRef.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryTxEvidenceRequest>): QueryTxEvidenceRequest {
    const message = createBaseQueryTxEvidenceRequest();
    message.network = object.network ?? "";
    message.ref = object.ref !== undefined && object.ref !== null ? TxEvidenceRef.fromPartial(object.ref) : undefined;
    return message;
  }

};

function createBaseQueryTxEvidenceResponse(): QueryTxEvidenceResponse {
  return {
    evidence: undefined
  };
}

export const QueryTxEvidenceResponse = {
  encode(message: QueryTxEvidenceResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.evidence !== undefined) {
      TxEvidenceView.encode(message.evidence, writer.uint32(10).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryTxEvidenceResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryTxEvidenceResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.evidence = TxEvidenceView.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryTxEvidenceResponse>): QueryTxEvidenceResponse {
    const message = createBaseQueryTxEvidenceResponse();
    message.evidence = object.evidence !== undefined && object.evidence !== null ? TxEvidenceView.fromPartial(object.evidence) : undefined;
    return message;
  }

};

function createBaseQueryTSSStateRequest(): QueryTSSStateRequest {
  return {
    walletId: new Uint8Array(),
    taskId: new Uint8Array(),
    afterSequence: Long.UZERO
  };
}

export const QueryTSSStateRequest = {
  encode(message: QueryTSSStateRequest, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.walletId.length !== 0) {
      writer.uint32(10).bytes(message.walletId);
    }

    if (message.taskId.length !== 0) {
      writer.uint32(18).bytes(message.taskId);
    }

    if (!message.afterSequence.isZero()) {
      writer.uint32(24).uint64(message.afterSequence);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryTSSStateRequest {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryTSSStateRequest();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.walletId = reader.bytes();
          break;

        case 2:
          message.taskId = reader.bytes();
          break;

        case 3:
          message.afterSequence = (reader.uint64() as Long);
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryTSSStateRequest>): QueryTSSStateRequest {
    const message = createBaseQueryTSSStateRequest();
    message.walletId = object.walletId ?? new Uint8Array();
    message.taskId = object.taskId ?? new Uint8Array();
    message.afterSequence = object.afterSequence !== undefined && object.afterSequence !== null ? Long.fromValue(object.afterSequence) : Long.UZERO;
    return message;
  }

};

function createBaseQueryTSSStateResponse(): QueryTSSStateResponse {
  return {
    current: undefined,
    pending: undefined,
    tasks: [],
    lastSequence: Long.UZERO,
    nextSequence: Long.UZERO,
    height: Long.ZERO
  };
}

export const QueryTSSStateResponse = {
  encode(message: QueryTSSStateResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.current !== undefined) {
      TSSCommittee.encode(message.current, writer.uint32(10).fork()).ldelim();
    }

    if (message.pending !== undefined) {
      TSSCommittee.encode(message.pending, writer.uint32(18).fork()).ldelim();
    }

    for (const v of message.tasks) {
      TSSCeremony.encode(v!, writer.uint32(26).fork()).ldelim();
    }

    if (!message.lastSequence.isZero()) {
      writer.uint32(32).uint64(message.lastSequence);
    }

    if (!message.nextSequence.isZero()) {
      writer.uint32(40).uint64(message.nextSequence);
    }

    if (!message.height.isZero()) {
      writer.uint32(48).int64(message.height);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryTSSStateResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryTSSStateResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.current = TSSCommittee.decode(reader, reader.uint32());
          break;

        case 2:
          message.pending = TSSCommittee.decode(reader, reader.uint32());
          break;

        case 3:
          message.tasks.push(TSSCeremony.decode(reader, reader.uint32()));
          break;

        case 4:
          message.lastSequence = (reader.uint64() as Long);
          break;

        case 5:
          message.nextSequence = (reader.uint64() as Long);
          break;

        case 6:
          message.height = (reader.int64() as Long);
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryTSSStateResponse>): QueryTSSStateResponse {
    const message = createBaseQueryTSSStateResponse();
    message.current = object.current !== undefined && object.current !== null ? TSSCommittee.fromPartial(object.current) : undefined;
    message.pending = object.pending !== undefined && object.pending !== null ? TSSCommittee.fromPartial(object.pending) : undefined;
    message.tasks = object.tasks?.map(e => TSSCeremony.fromPartial(e)) || [];
    message.lastSequence = object.lastSequence !== undefined && object.lastSequence !== null ? Long.fromValue(object.lastSequence) : Long.UZERO;
    message.nextSequence = object.nextSequence !== undefined && object.nextSequence !== null ? Long.fromValue(object.nextSequence) : Long.UZERO;
    message.height = object.height !== undefined && object.height !== null ? Long.fromValue(object.height) : Long.ZERO;
    return message;
  }

};

function createBaseMsgConfigureTSSAddressPolicy(): MsgConfigureTSSAddressPolicy {
  return {
    authority: "",
    expectedPolicyVersion: Long.UZERO,
    walletId: new Uint8Array(),
    rootId: new Uint8Array(),
    generationRule: 0,
    branch: 0,
    enabled: false
  };
}

export const MsgConfigureTSSAddressPolicy = {
  encode(message: MsgConfigureTSSAddressPolicy, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.authority !== "") {
      writer.uint32(10).string(message.authority);
    }

    if (!message.expectedPolicyVersion.isZero()) {
      writer.uint32(16).uint64(message.expectedPolicyVersion);
    }

    if (message.walletId.length !== 0) {
      writer.uint32(26).bytes(message.walletId);
    }

    if (message.rootId.length !== 0) {
      writer.uint32(34).bytes(message.rootId);
    }

    if (message.generationRule !== 0) {
      writer.uint32(40).uint32(message.generationRule);
    }

    if (message.branch !== 0) {
      writer.uint32(48).uint32(message.branch);
    }

    if (message.enabled === true) {
      writer.uint32(64).bool(message.enabled);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgConfigureTSSAddressPolicy {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgConfigureTSSAddressPolicy();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.authority = reader.string();
          break;

        case 2:
          message.expectedPolicyVersion = (reader.uint64() as Long);
          break;

        case 3:
          message.walletId = reader.bytes();
          break;

        case 4:
          message.rootId = reader.bytes();
          break;

        case 5:
          message.generationRule = reader.uint32();
          break;

        case 6:
          message.branch = reader.uint32();
          break;

        case 8:
          message.enabled = reader.bool();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgConfigureTSSAddressPolicy>): MsgConfigureTSSAddressPolicy {
    const message = createBaseMsgConfigureTSSAddressPolicy();
    message.authority = object.authority ?? "";
    message.expectedPolicyVersion = object.expectedPolicyVersion !== undefined && object.expectedPolicyVersion !== null ? Long.fromValue(object.expectedPolicyVersion) : Long.UZERO;
    message.walletId = object.walletId ?? new Uint8Array();
    message.rootId = object.rootId ?? new Uint8Array();
    message.generationRule = object.generationRule ?? 0;
    message.branch = object.branch ?? 0;
    message.enabled = object.enabled ?? false;
    return message;
  }

};

function createBaseMsgConfigureTSSAddressPolicyResponse(): MsgConfigureTSSAddressPolicyResponse {
  return {
    policyVersion: Long.UZERO
  };
}

export const MsgConfigureTSSAddressPolicyResponse = {
  encode(message: MsgConfigureTSSAddressPolicyResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (!message.policyVersion.isZero()) {
      writer.uint32(8).uint64(message.policyVersion);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgConfigureTSSAddressPolicyResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgConfigureTSSAddressPolicyResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.policyVersion = (reader.uint64() as Long);
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgConfigureTSSAddressPolicyResponse>): MsgConfigureTSSAddressPolicyResponse {
    const message = createBaseMsgConfigureTSSAddressPolicyResponse();
    message.policyVersion = object.policyVersion !== undefined && object.policyVersion !== null ? Long.fromValue(object.policyVersion) : Long.UZERO;
    return message;
  }

};

function createBaseMsgFinalizeDerivedDepositAddress(): MsgFinalizeDerivedDepositAddress {
  return {
    sender: "",
    recipient: "",
    requestId: Long.UZERO
  };
}

export const MsgFinalizeDerivedDepositAddress = {
  encode(message: MsgFinalizeDerivedDepositAddress, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.sender !== "") {
      writer.uint32(10).string(message.sender);
    }

    if (message.recipient !== "") {
      writer.uint32(18).string(message.recipient);
    }

    if (!message.requestId.isZero()) {
      writer.uint32(24).uint64(message.requestId);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgFinalizeDerivedDepositAddress {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgFinalizeDerivedDepositAddress();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.sender = reader.string();
          break;

        case 2:
          message.recipient = reader.string();
          break;

        case 3:
          message.requestId = (reader.uint64() as Long);
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgFinalizeDerivedDepositAddress>): MsgFinalizeDerivedDepositAddress {
    const message = createBaseMsgFinalizeDerivedDepositAddress();
    message.sender = object.sender ?? "";
    message.recipient = object.recipient ?? "";
    message.requestId = object.requestId !== undefined && object.requestId !== null ? Long.fromValue(object.requestId) : Long.UZERO;
    return message;
  }

};

function createBaseMsgFinalizeDerivedDepositAddressResponse(): MsgFinalizeDerivedDepositAddressResponse {
  return {
    address: undefined,
    created: false
  };
}

export const MsgFinalizeDerivedDepositAddressResponse = {
  encode(message: MsgFinalizeDerivedDepositAddressResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.address !== undefined) {
      DepositAddressView.encode(message.address, writer.uint32(10).fork()).ldelim();
    }

    if (message.created === true) {
      writer.uint32(16).bool(message.created);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgFinalizeDerivedDepositAddressResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgFinalizeDerivedDepositAddressResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.address = DepositAddressView.decode(reader, reader.uint32());
          break;

        case 2:
          message.created = reader.bool();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgFinalizeDerivedDepositAddressResponse>): MsgFinalizeDerivedDepositAddressResponse {
    const message = createBaseMsgFinalizeDerivedDepositAddressResponse();
    message.address = object.address !== undefined && object.address !== null ? DepositAddressView.fromPartial(object.address) : undefined;
    message.created = object.created ?? false;
    return message;
  }

};

function createBaseTSSAddressPolicyView(): TSSAddressPolicyView {
  return {
    registryFormat: 0,
    policyVersion: Long.UZERO,
    naxaChainId: "",
    network: "",
    bitcoinGenesis: new Uint8Array(),
    walletId: new Uint8Array(),
    rootId: new Uint8Array(),
    rootPoint: new Uint8Array(),
    chainCode: new Uint8Array(),
    generationRule: 0,
    branch: 0,
    enabled: false,
    configuredKeyEpoch: Long.UZERO,
    addressCapacity: Long.UZERO
  };
}

export const TSSAddressPolicyView = {
  encode(message: TSSAddressPolicyView, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.registryFormat !== 0) {
      writer.uint32(8).uint32(message.registryFormat);
    }

    if (!message.policyVersion.isZero()) {
      writer.uint32(16).uint64(message.policyVersion);
    }

    if (message.naxaChainId !== "") {
      writer.uint32(26).string(message.naxaChainId);
    }

    if (message.network !== "") {
      writer.uint32(34).string(message.network);
    }

    if (message.bitcoinGenesis.length !== 0) {
      writer.uint32(42).bytes(message.bitcoinGenesis);
    }

    if (message.walletId.length !== 0) {
      writer.uint32(50).bytes(message.walletId);
    }

    if (message.rootId.length !== 0) {
      writer.uint32(58).bytes(message.rootId);
    }

    if (message.rootPoint.length !== 0) {
      writer.uint32(66).bytes(message.rootPoint);
    }

    if (message.chainCode.length !== 0) {
      writer.uint32(74).bytes(message.chainCode);
    }

    if (message.generationRule !== 0) {
      writer.uint32(80).uint32(message.generationRule);
    }

    if (message.branch !== 0) {
      writer.uint32(88).uint32(message.branch);
    }

    if (message.enabled === true) {
      writer.uint32(104).bool(message.enabled);
    }

    if (!message.configuredKeyEpoch.isZero()) {
      writer.uint32(112).uint64(message.configuredKeyEpoch);
    }

    if (!message.addressCapacity.isZero()) {
      writer.uint32(120).uint64(message.addressCapacity);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): TSSAddressPolicyView {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseTSSAddressPolicyView();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.registryFormat = reader.uint32();
          break;

        case 2:
          message.policyVersion = (reader.uint64() as Long);
          break;

        case 3:
          message.naxaChainId = reader.string();
          break;

        case 4:
          message.network = reader.string();
          break;

        case 5:
          message.bitcoinGenesis = reader.bytes();
          break;

        case 6:
          message.walletId = reader.bytes();
          break;

        case 7:
          message.rootId = reader.bytes();
          break;

        case 8:
          message.rootPoint = reader.bytes();
          break;

        case 9:
          message.chainCode = reader.bytes();
          break;

        case 10:
          message.generationRule = reader.uint32();
          break;

        case 11:
          message.branch = reader.uint32();
          break;

        case 13:
          message.enabled = reader.bool();
          break;

        case 14:
          message.configuredKeyEpoch = (reader.uint64() as Long);
          break;

        case 15:
          message.addressCapacity = (reader.uint64() as Long);
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<TSSAddressPolicyView>): TSSAddressPolicyView {
    const message = createBaseTSSAddressPolicyView();
    message.registryFormat = object.registryFormat ?? 0;
    message.policyVersion = object.policyVersion !== undefined && object.policyVersion !== null ? Long.fromValue(object.policyVersion) : Long.UZERO;
    message.naxaChainId = object.naxaChainId ?? "";
    message.network = object.network ?? "";
    message.bitcoinGenesis = object.bitcoinGenesis ?? new Uint8Array();
    message.walletId = object.walletId ?? new Uint8Array();
    message.rootId = object.rootId ?? new Uint8Array();
    message.rootPoint = object.rootPoint ?? new Uint8Array();
    message.chainCode = object.chainCode ?? new Uint8Array();
    message.generationRule = object.generationRule ?? 0;
    message.branch = object.branch ?? 0;
    message.enabled = object.enabled ?? false;
    message.configuredKeyEpoch = object.configuredKeyEpoch !== undefined && object.configuredKeyEpoch !== null ? Long.fromValue(object.configuredKeyEpoch) : Long.UZERO;
    message.addressCapacity = object.addressCapacity !== undefined && object.addressCapacity !== null ? Long.fromValue(object.addressCapacity) : Long.UZERO;
    return message;
  }

};

function createBaseQueryTSSAddressPolicyRequest(): QueryTSSAddressPolicyRequest {
  return {};
}

export const QueryTSSAddressPolicyRequest = {
  encode(_: QueryTSSAddressPolicyRequest, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryTSSAddressPolicyRequest {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryTSSAddressPolicyRequest();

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

  fromPartial(_: DeepPartial<QueryTSSAddressPolicyRequest>): QueryTSSAddressPolicyRequest {
    const message = createBaseQueryTSSAddressPolicyRequest();
    return message;
  }

};

function createBaseQueryTSSAddressPolicyResponse(): QueryTSSAddressPolicyResponse {
  return {
    configured: false,
    policy: undefined,
    paused: false,
    revision: Long.UZERO,
    safetyStateVersion: Long.UZERO
  };
}

export const QueryTSSAddressPolicyResponse = {
  encode(message: QueryTSSAddressPolicyResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.configured === true) {
      writer.uint32(8).bool(message.configured);
    }

    if (message.policy !== undefined) {
      TSSAddressPolicyView.encode(message.policy, writer.uint32(18).fork()).ldelim();
    }

    if (message.paused === true) {
      writer.uint32(24).bool(message.paused);
    }

    if (!message.revision.isZero()) {
      writer.uint32(32).uint64(message.revision);
    }

    if (!message.safetyStateVersion.isZero()) {
      writer.uint32(40).uint64(message.safetyStateVersion);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryTSSAddressPolicyResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryTSSAddressPolicyResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.configured = reader.bool();
          break;

        case 2:
          message.policy = TSSAddressPolicyView.decode(reader, reader.uint32());
          break;

        case 3:
          message.paused = reader.bool();
          break;

        case 4:
          message.revision = (reader.uint64() as Long);
          break;

        case 5:
          message.safetyStateVersion = (reader.uint64() as Long);
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryTSSAddressPolicyResponse>): QueryTSSAddressPolicyResponse {
    const message = createBaseQueryTSSAddressPolicyResponse();
    message.configured = object.configured ?? false;
    message.policy = object.policy !== undefined && object.policy !== null ? TSSAddressPolicyView.fromPartial(object.policy) : undefined;
    message.paused = object.paused ?? false;
    message.revision = object.revision !== undefined && object.revision !== null ? Long.fromValue(object.revision) : Long.UZERO;
    message.safetyStateVersion = object.safetyStateVersion !== undefined && object.safetyStateVersion !== null ? Long.fromValue(object.safetyStateVersion) : Long.UZERO;
    return message;
  }

};

function createBaseQueryRegistryManifestV2Request(): QueryRegistryManifestV2Request {
  return {};
}

export const QueryRegistryManifestV2Request = {
  encode(_: QueryRegistryManifestV2Request, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryRegistryManifestV2Request {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryRegistryManifestV2Request();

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

  fromPartial(_: DeepPartial<QueryRegistryManifestV2Request>): QueryRegistryManifestV2Request {
    const message = createBaseQueryRegistryManifestV2Request();
    return message;
  }

};

function createBaseQueryRegistryManifestV2Response(): QueryRegistryManifestV2Response {
  return {
    snapshot: undefined
  };
}

export const QueryRegistryManifestV2Response = {
  encode(message: QueryRegistryManifestV2Response, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.snapshot !== undefined) {
      RegistrySnapshotRefV2.encode(message.snapshot, writer.uint32(10).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryRegistryManifestV2Response {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryRegistryManifestV2Response();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.snapshot = RegistrySnapshotRefV2.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryRegistryManifestV2Response>): QueryRegistryManifestV2Response {
    const message = createBaseQueryRegistryManifestV2Response();
    message.snapshot = object.snapshot !== undefined && object.snapshot !== null ? RegistrySnapshotRefV2.fromPartial(object.snapshot) : undefined;
    return message;
  }

};

function createBaseQueryRegistryRevisionsV2Request(): QueryRegistryRevisionsV2Request {
  return {
    snapshot: undefined,
    afterRevision: Long.UZERO,
    limit: 0
  };
}

export const QueryRegistryRevisionsV2Request = {
  encode(message: QueryRegistryRevisionsV2Request, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.snapshot !== undefined) {
      RegistrySnapshotRefV2.encode(message.snapshot, writer.uint32(10).fork()).ldelim();
    }

    if (!message.afterRevision.isZero()) {
      writer.uint32(16).uint64(message.afterRevision);
    }

    if (message.limit !== 0) {
      writer.uint32(24).uint32(message.limit);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryRegistryRevisionsV2Request {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryRegistryRevisionsV2Request();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.snapshot = RegistrySnapshotRefV2.decode(reader, reader.uint32());
          break;

        case 2:
          message.afterRevision = (reader.uint64() as Long);
          break;

        case 3:
          message.limit = reader.uint32();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryRegistryRevisionsV2Request>): QueryRegistryRevisionsV2Request {
    const message = createBaseQueryRegistryRevisionsV2Request();
    message.snapshot = object.snapshot !== undefined && object.snapshot !== null ? RegistrySnapshotRefV2.fromPartial(object.snapshot) : undefined;
    message.afterRevision = object.afterRevision !== undefined && object.afterRevision !== null ? Long.fromValue(object.afterRevision) : Long.UZERO;
    message.limit = object.limit ?? 0;
    return message;
  }

};

function createBaseQueryRegistryRevisionsV2Response(): QueryRegistryRevisionsV2Response {
  return {
    snapshot: undefined,
    events: [],
    nextRevision: Long.UZERO,
    complete: false
  };
}

export const QueryRegistryRevisionsV2Response = {
  encode(message: QueryRegistryRevisionsV2Response, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.snapshot !== undefined) {
      RegistrySnapshotRefV2.encode(message.snapshot, writer.uint32(10).fork()).ldelim();
    }

    for (const v of message.events) {
      PublicRegistryRevisionV2.encode(v!, writer.uint32(18).fork()).ldelim();
    }

    if (!message.nextRevision.isZero()) {
      writer.uint32(24).uint64(message.nextRevision);
    }

    if (message.complete === true) {
      writer.uint32(32).bool(message.complete);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryRegistryRevisionsV2Response {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryRegistryRevisionsV2Response();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.snapshot = RegistrySnapshotRefV2.decode(reader, reader.uint32());
          break;

        case 2:
          message.events.push(PublicRegistryRevisionV2.decode(reader, reader.uint32()));
          break;

        case 3:
          message.nextRevision = (reader.uint64() as Long);
          break;

        case 4:
          message.complete = reader.bool();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryRegistryRevisionsV2Response>): QueryRegistryRevisionsV2Response {
    const message = createBaseQueryRegistryRevisionsV2Response();
    message.snapshot = object.snapshot !== undefined && object.snapshot !== null ? RegistrySnapshotRefV2.fromPartial(object.snapshot) : undefined;
    message.events = object.events?.map(e => PublicRegistryRevisionV2.fromPartial(e)) || [];
    message.nextRevision = object.nextRevision !== undefined && object.nextRevision !== null ? Long.fromValue(object.nextRevision) : Long.UZERO;
    message.complete = object.complete ?? false;
    return message;
  }

};

function createBaseWithdrawalParams(): WithdrawalParams {
  return {
    enabled: false,
    version: Long.UZERO,
    minimumOutputSat: Long.UZERO,
    minGrossSat: Long.UZERO,
    maxGrossSat: Long.UZERO,
    minRate: Long.UZERO,
    maxRate: Long.UZERO,
    maxFeeSat: Long.UZERO,
    ttl: Long.UZERO,
    maxOpen: Long.UZERO,
    perOwnerOpen: Long.UZERO
  };
}

export const WithdrawalParams = {
  encode(message: WithdrawalParams, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.enabled === true) {
      writer.uint32(8).bool(message.enabled);
    }

    if (!message.version.isZero()) {
      writer.uint32(16).uint64(message.version);
    }

    if (!message.minimumOutputSat.isZero()) {
      writer.uint32(24).uint64(message.minimumOutputSat);
    }

    if (!message.minGrossSat.isZero()) {
      writer.uint32(32).uint64(message.minGrossSat);
    }

    if (!message.maxGrossSat.isZero()) {
      writer.uint32(40).uint64(message.maxGrossSat);
    }

    if (!message.minRate.isZero()) {
      writer.uint32(48).uint64(message.minRate);
    }

    if (!message.maxRate.isZero()) {
      writer.uint32(56).uint64(message.maxRate);
    }

    if (!message.maxFeeSat.isZero()) {
      writer.uint32(64).uint64(message.maxFeeSat);
    }

    if (!message.ttl.isZero()) {
      writer.uint32(72).uint64(message.ttl);
    }

    if (!message.maxOpen.isZero()) {
      writer.uint32(80).uint64(message.maxOpen);
    }

    if (!message.perOwnerOpen.isZero()) {
      writer.uint32(88).uint64(message.perOwnerOpen);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): WithdrawalParams {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseWithdrawalParams();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.enabled = reader.bool();
          break;

        case 2:
          message.version = (reader.uint64() as Long);
          break;

        case 3:
          message.minimumOutputSat = (reader.uint64() as Long);
          break;

        case 4:
          message.minGrossSat = (reader.uint64() as Long);
          break;

        case 5:
          message.maxGrossSat = (reader.uint64() as Long);
          break;

        case 6:
          message.minRate = (reader.uint64() as Long);
          break;

        case 7:
          message.maxRate = (reader.uint64() as Long);
          break;

        case 8:
          message.maxFeeSat = (reader.uint64() as Long);
          break;

        case 9:
          message.ttl = (reader.uint64() as Long);
          break;

        case 10:
          message.maxOpen = (reader.uint64() as Long);
          break;

        case 11:
          message.perOwnerOpen = (reader.uint64() as Long);
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<WithdrawalParams>): WithdrawalParams {
    const message = createBaseWithdrawalParams();
    message.enabled = object.enabled ?? false;
    message.version = object.version !== undefined && object.version !== null ? Long.fromValue(object.version) : Long.UZERO;
    message.minimumOutputSat = object.minimumOutputSat !== undefined && object.minimumOutputSat !== null ? Long.fromValue(object.minimumOutputSat) : Long.UZERO;
    message.minGrossSat = object.minGrossSat !== undefined && object.minGrossSat !== null ? Long.fromValue(object.minGrossSat) : Long.UZERO;
    message.maxGrossSat = object.maxGrossSat !== undefined && object.maxGrossSat !== null ? Long.fromValue(object.maxGrossSat) : Long.UZERO;
    message.minRate = object.minRate !== undefined && object.minRate !== null ? Long.fromValue(object.minRate) : Long.UZERO;
    message.maxRate = object.maxRate !== undefined && object.maxRate !== null ? Long.fromValue(object.maxRate) : Long.UZERO;
    message.maxFeeSat = object.maxFeeSat !== undefined && object.maxFeeSat !== null ? Long.fromValue(object.maxFeeSat) : Long.UZERO;
    message.ttl = object.ttl !== undefined && object.ttl !== null ? Long.fromValue(object.ttl) : Long.UZERO;
    message.maxOpen = object.maxOpen !== undefined && object.maxOpen !== null ? Long.fromValue(object.maxOpen) : Long.UZERO;
    message.perOwnerOpen = object.perOwnerOpen !== undefined && object.perOwnerOpen !== null ? Long.fromValue(object.perOwnerOpen) : Long.UZERO;
    return message;
  }

};

function createBaseWithdrawalOutpoint(): WithdrawalOutpoint {
  return {
    txid: new Uint8Array(),
    vout: 0
  };
}

export const WithdrawalOutpoint = {
  encode(message: WithdrawalOutpoint, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.txid.length !== 0) {
      writer.uint32(10).bytes(message.txid);
    }

    if (message.vout !== 0) {
      writer.uint32(16).uint32(message.vout);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): WithdrawalOutpoint {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseWithdrawalOutpoint();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.txid = reader.bytes();
          break;

        case 2:
          message.vout = reader.uint32();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<WithdrawalOutpoint>): WithdrawalOutpoint {
    const message = createBaseWithdrawalOutpoint();
    message.txid = object.txid ?? new Uint8Array();
    message.vout = object.vout ?? 0;
    return message;
  }

};

function createBaseWithdrawalView(): WithdrawalView {
  return {
    requestId: new Uint8Array(),
    owner: "",
    state: "",
    grossSat: Long.UZERO,
    minReceiveSat: Long.UZERO,
    maxFeeSat: Long.UZERO,
    revision: Long.UZERO,
    destinationScript: new Uint8Array(),
    contractJson: new Uint8Array()
  };
}

export const WithdrawalView = {
  encode(message: WithdrawalView, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.requestId.length !== 0) {
      writer.uint32(10).bytes(message.requestId);
    }

    if (message.owner !== "") {
      writer.uint32(18).string(message.owner);
    }

    if (message.state !== "") {
      writer.uint32(26).string(message.state);
    }

    if (!message.grossSat.isZero()) {
      writer.uint32(32).uint64(message.grossSat);
    }

    if (!message.minReceiveSat.isZero()) {
      writer.uint32(40).uint64(message.minReceiveSat);
    }

    if (!message.maxFeeSat.isZero()) {
      writer.uint32(48).uint64(message.maxFeeSat);
    }

    if (!message.revision.isZero()) {
      writer.uint32(56).uint64(message.revision);
    }

    if (message.destinationScript.length !== 0) {
      writer.uint32(66).bytes(message.destinationScript);
    }

    if (message.contractJson.length !== 0) {
      writer.uint32(74).bytes(message.contractJson);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): WithdrawalView {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseWithdrawalView();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.requestId = reader.bytes();
          break;

        case 2:
          message.owner = reader.string();
          break;

        case 3:
          message.state = reader.string();
          break;

        case 4:
          message.grossSat = (reader.uint64() as Long);
          break;

        case 5:
          message.minReceiveSat = (reader.uint64() as Long);
          break;

        case 6:
          message.maxFeeSat = (reader.uint64() as Long);
          break;

        case 7:
          message.revision = (reader.uint64() as Long);
          break;

        case 8:
          message.destinationScript = reader.bytes();
          break;

        case 9:
          message.contractJson = reader.bytes();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<WithdrawalView>): WithdrawalView {
    const message = createBaseWithdrawalView();
    message.requestId = object.requestId ?? new Uint8Array();
    message.owner = object.owner ?? "";
    message.state = object.state ?? "";
    message.grossSat = object.grossSat !== undefined && object.grossSat !== null ? Long.fromValue(object.grossSat) : Long.UZERO;
    message.minReceiveSat = object.minReceiveSat !== undefined && object.minReceiveSat !== null ? Long.fromValue(object.minReceiveSat) : Long.UZERO;
    message.maxFeeSat = object.maxFeeSat !== undefined && object.maxFeeSat !== null ? Long.fromValue(object.maxFeeSat) : Long.UZERO;
    message.revision = object.revision !== undefined && object.revision !== null ? Long.fromValue(object.revision) : Long.UZERO;
    message.destinationScript = object.destinationScript ?? new Uint8Array();
    message.contractJson = object.contractJson ?? new Uint8Array();
    return message;
  }

};

function createBaseWithdrawalPlanView(): WithdrawalPlanView {
  return {
    planId: new Uint8Array(),
    requestId: new Uint8Array(),
    revision: Long.UZERO,
    state: "",
    expiryHeight: Long.UZERO,
    receiveSat: Long.UZERO,
    feeSat: Long.UZERO,
    changeSat: Long.UZERO,
    vsize: Long.UZERO,
    unsignedTx: new Uint8Array(),
    contractJson: new Uint8Array(),
    validationStatus: ""
  };
}

export const WithdrawalPlanView = {
  encode(message: WithdrawalPlanView, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.planId.length !== 0) {
      writer.uint32(10).bytes(message.planId);
    }

    if (message.requestId.length !== 0) {
      writer.uint32(18).bytes(message.requestId);
    }

    if (!message.revision.isZero()) {
      writer.uint32(24).uint64(message.revision);
    }

    if (message.state !== "") {
      writer.uint32(34).string(message.state);
    }

    if (!message.expiryHeight.isZero()) {
      writer.uint32(40).uint64(message.expiryHeight);
    }

    if (!message.receiveSat.isZero()) {
      writer.uint32(48).uint64(message.receiveSat);
    }

    if (!message.feeSat.isZero()) {
      writer.uint32(56).uint64(message.feeSat);
    }

    if (!message.changeSat.isZero()) {
      writer.uint32(64).uint64(message.changeSat);
    }

    if (!message.vsize.isZero()) {
      writer.uint32(72).uint64(message.vsize);
    }

    if (message.unsignedTx.length !== 0) {
      writer.uint32(82).bytes(message.unsignedTx);
    }

    if (message.contractJson.length !== 0) {
      writer.uint32(90).bytes(message.contractJson);
    }

    if (message.validationStatus !== "") {
      writer.uint32(98).string(message.validationStatus);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): WithdrawalPlanView {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseWithdrawalPlanView();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.planId = reader.bytes();
          break;

        case 2:
          message.requestId = reader.bytes();
          break;

        case 3:
          message.revision = (reader.uint64() as Long);
          break;

        case 4:
          message.state = reader.string();
          break;

        case 5:
          message.expiryHeight = (reader.uint64() as Long);
          break;

        case 6:
          message.receiveSat = (reader.uint64() as Long);
          break;

        case 7:
          message.feeSat = (reader.uint64() as Long);
          break;

        case 8:
          message.changeSat = (reader.uint64() as Long);
          break;

        case 9:
          message.vsize = (reader.uint64() as Long);
          break;

        case 10:
          message.unsignedTx = reader.bytes();
          break;

        case 11:
          message.contractJson = reader.bytes();
          break;

        case 12:
          message.validationStatus = reader.string();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<WithdrawalPlanView>): WithdrawalPlanView {
    const message = createBaseWithdrawalPlanView();
    message.planId = object.planId ?? new Uint8Array();
    message.requestId = object.requestId ?? new Uint8Array();
    message.revision = object.revision !== undefined && object.revision !== null ? Long.fromValue(object.revision) : Long.UZERO;
    message.state = object.state ?? "";
    message.expiryHeight = object.expiryHeight !== undefined && object.expiryHeight !== null ? Long.fromValue(object.expiryHeight) : Long.UZERO;
    message.receiveSat = object.receiveSat !== undefined && object.receiveSat !== null ? Long.fromValue(object.receiveSat) : Long.UZERO;
    message.feeSat = object.feeSat !== undefined && object.feeSat !== null ? Long.fromValue(object.feeSat) : Long.UZERO;
    message.changeSat = object.changeSat !== undefined && object.changeSat !== null ? Long.fromValue(object.changeSat) : Long.UZERO;
    message.vsize = object.vsize !== undefined && object.vsize !== null ? Long.fromValue(object.vsize) : Long.UZERO;
    message.unsignedTx = object.unsignedTx ?? new Uint8Array();
    message.contractJson = object.contractJson ?? new Uint8Array();
    message.validationStatus = object.validationStatus ?? "";
    return message;
  }

};

function createBaseMsgConfigureWithdrawalParams(): MsgConfigureWithdrawalParams {
  return {
    authority: "",
    params: undefined
  };
}

export const MsgConfigureWithdrawalParams = {
  encode(message: MsgConfigureWithdrawalParams, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.authority !== "") {
      writer.uint32(10).string(message.authority);
    }

    if (message.params !== undefined) {
      WithdrawalParams.encode(message.params, writer.uint32(18).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgConfigureWithdrawalParams {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgConfigureWithdrawalParams();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.authority = reader.string();
          break;

        case 2:
          message.params = WithdrawalParams.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgConfigureWithdrawalParams>): MsgConfigureWithdrawalParams {
    const message = createBaseMsgConfigureWithdrawalParams();
    message.authority = object.authority ?? "";
    message.params = object.params !== undefined && object.params !== null ? WithdrawalParams.fromPartial(object.params) : undefined;
    return message;
  }

};

function createBaseMsgConfigureWithdrawalParamsResponse(): MsgConfigureWithdrawalParamsResponse {
  return {};
}

export const MsgConfigureWithdrawalParamsResponse = {
  encode(_: MsgConfigureWithdrawalParamsResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgConfigureWithdrawalParamsResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgConfigureWithdrawalParamsResponse();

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

  fromPartial(_: DeepPartial<MsgConfigureWithdrawalParamsResponse>): MsgConfigureWithdrawalParamsResponse {
    const message = createBaseMsgConfigureWithdrawalParamsResponse();
    return message;
  }

};

function createBaseMsgRequestWithdrawal(): MsgRequestWithdrawal {
  return {
    owner: "",
    clientId: new Uint8Array(),
    destination: "",
    grossSat: Long.UZERO,
    minReceiveSat: Long.UZERO,
    maxFeeSat: Long.UZERO
  };
}

export const MsgRequestWithdrawal = {
  encode(message: MsgRequestWithdrawal, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.owner !== "") {
      writer.uint32(10).string(message.owner);
    }

    if (message.clientId.length !== 0) {
      writer.uint32(18).bytes(message.clientId);
    }

    if (message.destination !== "") {
      writer.uint32(26).string(message.destination);
    }

    if (!message.grossSat.isZero()) {
      writer.uint32(32).uint64(message.grossSat);
    }

    if (!message.minReceiveSat.isZero()) {
      writer.uint32(40).uint64(message.minReceiveSat);
    }

    if (!message.maxFeeSat.isZero()) {
      writer.uint32(48).uint64(message.maxFeeSat);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgRequestWithdrawal {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgRequestWithdrawal();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.owner = reader.string();
          break;

        case 2:
          message.clientId = reader.bytes();
          break;

        case 3:
          message.destination = reader.string();
          break;

        case 4:
          message.grossSat = (reader.uint64() as Long);
          break;

        case 5:
          message.minReceiveSat = (reader.uint64() as Long);
          break;

        case 6:
          message.maxFeeSat = (reader.uint64() as Long);
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgRequestWithdrawal>): MsgRequestWithdrawal {
    const message = createBaseMsgRequestWithdrawal();
    message.owner = object.owner ?? "";
    message.clientId = object.clientId ?? new Uint8Array();
    message.destination = object.destination ?? "";
    message.grossSat = object.grossSat !== undefined && object.grossSat !== null ? Long.fromValue(object.grossSat) : Long.UZERO;
    message.minReceiveSat = object.minReceiveSat !== undefined && object.minReceiveSat !== null ? Long.fromValue(object.minReceiveSat) : Long.UZERO;
    message.maxFeeSat = object.maxFeeSat !== undefined && object.maxFeeSat !== null ? Long.fromValue(object.maxFeeSat) : Long.UZERO;
    return message;
  }

};

function createBaseMsgRequestWithdrawalResponse(): MsgRequestWithdrawalResponse {
  return {
    request: undefined,
    alreadyRequested: false
  };
}

export const MsgRequestWithdrawalResponse = {
  encode(message: MsgRequestWithdrawalResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.request !== undefined) {
      WithdrawalView.encode(message.request, writer.uint32(10).fork()).ldelim();
    }

    if (message.alreadyRequested === true) {
      writer.uint32(16).bool(message.alreadyRequested);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgRequestWithdrawalResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgRequestWithdrawalResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.request = WithdrawalView.decode(reader, reader.uint32());
          break;

        case 2:
          message.alreadyRequested = reader.bool();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgRequestWithdrawalResponse>): MsgRequestWithdrawalResponse {
    const message = createBaseMsgRequestWithdrawalResponse();
    message.request = object.request !== undefined && object.request !== null ? WithdrawalView.fromPartial(object.request) : undefined;
    message.alreadyRequested = object.alreadyRequested ?? false;
    return message;
  }

};

function createBaseMsgProposeWithdrawalPlan(): MsgProposeWithdrawalPlan {
  return {
    sender: "",
    requestId: new Uint8Array(),
    inputs: [],
    feeRateSatVb: Long.UZERO
  };
}

export const MsgProposeWithdrawalPlan = {
  encode(message: MsgProposeWithdrawalPlan, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.sender !== "") {
      writer.uint32(10).string(message.sender);
    }

    if (message.requestId.length !== 0) {
      writer.uint32(18).bytes(message.requestId);
    }

    for (const v of message.inputs) {
      WithdrawalOutpoint.encode(v!, writer.uint32(26).fork()).ldelim();
    }

    if (!message.feeRateSatVb.isZero()) {
      writer.uint32(32).uint64(message.feeRateSatVb);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgProposeWithdrawalPlan {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgProposeWithdrawalPlan();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.sender = reader.string();
          break;

        case 2:
          message.requestId = reader.bytes();
          break;

        case 3:
          message.inputs.push(WithdrawalOutpoint.decode(reader, reader.uint32()));
          break;

        case 4:
          message.feeRateSatVb = (reader.uint64() as Long);
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgProposeWithdrawalPlan>): MsgProposeWithdrawalPlan {
    const message = createBaseMsgProposeWithdrawalPlan();
    message.sender = object.sender ?? "";
    message.requestId = object.requestId ?? new Uint8Array();
    message.inputs = object.inputs?.map(e => WithdrawalOutpoint.fromPartial(e)) || [];
    message.feeRateSatVb = object.feeRateSatVb !== undefined && object.feeRateSatVb !== null ? Long.fromValue(object.feeRateSatVb) : Long.UZERO;
    return message;
  }

};

function createBaseMsgProposeWithdrawalPlanResponse(): MsgProposeWithdrawalPlanResponse {
  return {
    plan: undefined
  };
}

export const MsgProposeWithdrawalPlanResponse = {
  encode(message: MsgProposeWithdrawalPlanResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.plan !== undefined) {
      WithdrawalPlanView.encode(message.plan, writer.uint32(10).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgProposeWithdrawalPlanResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgProposeWithdrawalPlanResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.plan = WithdrawalPlanView.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgProposeWithdrawalPlanResponse>): MsgProposeWithdrawalPlanResponse {
    const message = createBaseMsgProposeWithdrawalPlanResponse();
    message.plan = object.plan !== undefined && object.plan !== null ? WithdrawalPlanView.fromPartial(object.plan) : undefined;
    return message;
  }

};

function createBaseMsgRevokeWithdrawalPlan(): MsgRevokeWithdrawalPlan {
  return {
    owner: "",
    requestId: new Uint8Array()
  };
}

export const MsgRevokeWithdrawalPlan = {
  encode(message: MsgRevokeWithdrawalPlan, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.owner !== "") {
      writer.uint32(10).string(message.owner);
    }

    if (message.requestId.length !== 0) {
      writer.uint32(18).bytes(message.requestId);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgRevokeWithdrawalPlan {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgRevokeWithdrawalPlan();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.owner = reader.string();
          break;

        case 2:
          message.requestId = reader.bytes();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgRevokeWithdrawalPlan>): MsgRevokeWithdrawalPlan {
    const message = createBaseMsgRevokeWithdrawalPlan();
    message.owner = object.owner ?? "";
    message.requestId = object.requestId ?? new Uint8Array();
    return message;
  }

};

function createBaseMsgRevokeWithdrawalPlanResponse(): MsgRevokeWithdrawalPlanResponse {
  return {};
}

export const MsgRevokeWithdrawalPlanResponse = {
  encode(_: MsgRevokeWithdrawalPlanResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgRevokeWithdrawalPlanResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgRevokeWithdrawalPlanResponse();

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

  fromPartial(_: DeepPartial<MsgRevokeWithdrawalPlanResponse>): MsgRevokeWithdrawalPlanResponse {
    const message = createBaseMsgRevokeWithdrawalPlanResponse();
    return message;
  }

};

function createBaseMsgCancelWithdrawal(): MsgCancelWithdrawal {
  return {
    owner: "",
    requestId: new Uint8Array()
  };
}

export const MsgCancelWithdrawal = {
  encode(message: MsgCancelWithdrawal, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.owner !== "") {
      writer.uint32(10).string(message.owner);
    }

    if (message.requestId.length !== 0) {
      writer.uint32(18).bytes(message.requestId);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgCancelWithdrawal {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgCancelWithdrawal();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.owner = reader.string();
          break;

        case 2:
          message.requestId = reader.bytes();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgCancelWithdrawal>): MsgCancelWithdrawal {
    const message = createBaseMsgCancelWithdrawal();
    message.owner = object.owner ?? "";
    message.requestId = object.requestId ?? new Uint8Array();
    return message;
  }

};

function createBaseMsgCancelWithdrawalResponse(): MsgCancelWithdrawalResponse {
  return {};
}

export const MsgCancelWithdrawalResponse = {
  encode(_: MsgCancelWithdrawalResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgCancelWithdrawalResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgCancelWithdrawalResponse();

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

  fromPartial(_: DeepPartial<MsgCancelWithdrawalResponse>): MsgCancelWithdrawalResponse {
    const message = createBaseMsgCancelWithdrawalResponse();
    return message;
  }

};

function createBaseQueryWithdrawalParamsRequest(): QueryWithdrawalParamsRequest {
  return {};
}

export const QueryWithdrawalParamsRequest = {
  encode(_: QueryWithdrawalParamsRequest, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryWithdrawalParamsRequest {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryWithdrawalParamsRequest();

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

  fromPartial(_: DeepPartial<QueryWithdrawalParamsRequest>): QueryWithdrawalParamsRequest {
    const message = createBaseQueryWithdrawalParamsRequest();
    return message;
  }

};

function createBaseQueryWithdrawalParamsResponse(): QueryWithdrawalParamsResponse {
  return {
    params: undefined,
    openRequests: Long.UZERO,
    lockedSat: Long.UZERO
  };
}

export const QueryWithdrawalParamsResponse = {
  encode(message: QueryWithdrawalParamsResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.params !== undefined) {
      WithdrawalParams.encode(message.params, writer.uint32(10).fork()).ldelim();
    }

    if (!message.openRequests.isZero()) {
      writer.uint32(16).uint64(message.openRequests);
    }

    if (!message.lockedSat.isZero()) {
      writer.uint32(24).uint64(message.lockedSat);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryWithdrawalParamsResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryWithdrawalParamsResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.params = WithdrawalParams.decode(reader, reader.uint32());
          break;

        case 2:
          message.openRequests = (reader.uint64() as Long);
          break;

        case 3:
          message.lockedSat = (reader.uint64() as Long);
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryWithdrawalParamsResponse>): QueryWithdrawalParamsResponse {
    const message = createBaseQueryWithdrawalParamsResponse();
    message.params = object.params !== undefined && object.params !== null ? WithdrawalParams.fromPartial(object.params) : undefined;
    message.openRequests = object.openRequests !== undefined && object.openRequests !== null ? Long.fromValue(object.openRequests) : Long.UZERO;
    message.lockedSat = object.lockedSat !== undefined && object.lockedSat !== null ? Long.fromValue(object.lockedSat) : Long.UZERO;
    return message;
  }

};

function createBaseQueryWithdrawalRequest(): QueryWithdrawalRequest {
  return {
    requestId: new Uint8Array()
  };
}

export const QueryWithdrawalRequest = {
  encode(message: QueryWithdrawalRequest, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.requestId.length !== 0) {
      writer.uint32(10).bytes(message.requestId);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryWithdrawalRequest {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryWithdrawalRequest();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.requestId = reader.bytes();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryWithdrawalRequest>): QueryWithdrawalRequest {
    const message = createBaseQueryWithdrawalRequest();
    message.requestId = object.requestId ?? new Uint8Array();
    return message;
  }

};

function createBaseQueryWithdrawalResponse(): QueryWithdrawalResponse {
  return {
    request: undefined
  };
}

export const QueryWithdrawalResponse = {
  encode(message: QueryWithdrawalResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.request !== undefined) {
      WithdrawalView.encode(message.request, writer.uint32(10).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryWithdrawalResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryWithdrawalResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.request = WithdrawalView.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryWithdrawalResponse>): QueryWithdrawalResponse {
    const message = createBaseQueryWithdrawalResponse();
    message.request = object.request !== undefined && object.request !== null ? WithdrawalView.fromPartial(object.request) : undefined;
    return message;
  }

};

function createBaseQueryWithdrawalsRequest(): QueryWithdrawalsRequest {
  return {
    owner: "",
    limit: Long.UZERO,
    pageKey: new Uint8Array()
  };
}

export const QueryWithdrawalsRequest = {
  encode(message: QueryWithdrawalsRequest, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.owner !== "") {
      writer.uint32(10).string(message.owner);
    }

    if (!message.limit.isZero()) {
      writer.uint32(16).uint64(message.limit);
    }

    if (message.pageKey.length !== 0) {
      writer.uint32(26).bytes(message.pageKey);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryWithdrawalsRequest {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryWithdrawalsRequest();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.owner = reader.string();
          break;

        case 2:
          message.limit = (reader.uint64() as Long);
          break;

        case 3:
          message.pageKey = reader.bytes();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryWithdrawalsRequest>): QueryWithdrawalsRequest {
    const message = createBaseQueryWithdrawalsRequest();
    message.owner = object.owner ?? "";
    message.limit = object.limit !== undefined && object.limit !== null ? Long.fromValue(object.limit) : Long.UZERO;
    message.pageKey = object.pageKey ?? new Uint8Array();
    return message;
  }

};

function createBaseQueryWithdrawalPaymentCandidatesRequest(): QueryWithdrawalPaymentCandidatesRequest {
  return {
    limit: 0,
    pageKey: new Uint8Array()
  };
}

export const QueryWithdrawalPaymentCandidatesRequest = {
  encode(message: QueryWithdrawalPaymentCandidatesRequest, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.limit !== 0) {
      writer.uint32(8).uint32(message.limit);
    }

    if (message.pageKey.length !== 0) {
      writer.uint32(18).bytes(message.pageKey);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryWithdrawalPaymentCandidatesRequest {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryWithdrawalPaymentCandidatesRequest();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.limit = reader.uint32();
          break;

        case 2:
          message.pageKey = reader.bytes();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryWithdrawalPaymentCandidatesRequest>): QueryWithdrawalPaymentCandidatesRequest {
    const message = createBaseQueryWithdrawalPaymentCandidatesRequest();
    message.limit = object.limit ?? 0;
    message.pageKey = object.pageKey ?? new Uint8Array();
    return message;
  }

};

function createBaseQueryWithdrawalPaymentCandidatesResponse(): QueryWithdrawalPaymentCandidatesResponse {
  return {
    permitIds: [],
    nextKey: new Uint8Array()
  };
}

export const QueryWithdrawalPaymentCandidatesResponse = {
  encode(message: QueryWithdrawalPaymentCandidatesResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    for (const v of message.permitIds) {
      writer.uint32(10).bytes(v!);
    }

    if (message.nextKey.length !== 0) {
      writer.uint32(18).bytes(message.nextKey);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryWithdrawalPaymentCandidatesResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryWithdrawalPaymentCandidatesResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.permitIds.push(reader.bytes());
          break;

        case 2:
          message.nextKey = reader.bytes();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryWithdrawalPaymentCandidatesResponse>): QueryWithdrawalPaymentCandidatesResponse {
    const message = createBaseQueryWithdrawalPaymentCandidatesResponse();
    message.permitIds = object.permitIds?.map(e => e) || [];
    message.nextKey = object.nextKey ?? new Uint8Array();
    return message;
  }

};

function createBaseQueryWithdrawalsResponse(): QueryWithdrawalsResponse {
  return {
    requests: [],
    nextKey: new Uint8Array()
  };
}

export const QueryWithdrawalsResponse = {
  encode(message: QueryWithdrawalsResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    for (const v of message.requests) {
      WithdrawalView.encode(v!, writer.uint32(10).fork()).ldelim();
    }

    if (message.nextKey.length !== 0) {
      writer.uint32(18).bytes(message.nextKey);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryWithdrawalsResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryWithdrawalsResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.requests.push(WithdrawalView.decode(reader, reader.uint32()));
          break;

        case 2:
          message.nextKey = reader.bytes();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryWithdrawalsResponse>): QueryWithdrawalsResponse {
    const message = createBaseQueryWithdrawalsResponse();
    message.requests = object.requests?.map(e => WithdrawalView.fromPartial(e)) || [];
    message.nextKey = object.nextKey ?? new Uint8Array();
    return message;
  }

};

function createBaseQueryWithdrawalPlanRequest(): QueryWithdrawalPlanRequest {
  return {
    requestId: new Uint8Array(),
    revision: Long.UZERO
  };
}

export const QueryWithdrawalPlanRequest = {
  encode(message: QueryWithdrawalPlanRequest, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.requestId.length !== 0) {
      writer.uint32(10).bytes(message.requestId);
    }

    if (!message.revision.isZero()) {
      writer.uint32(16).uint64(message.revision);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryWithdrawalPlanRequest {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryWithdrawalPlanRequest();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.requestId = reader.bytes();
          break;

        case 2:
          message.revision = (reader.uint64() as Long);
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryWithdrawalPlanRequest>): QueryWithdrawalPlanRequest {
    const message = createBaseQueryWithdrawalPlanRequest();
    message.requestId = object.requestId ?? new Uint8Array();
    message.revision = object.revision !== undefined && object.revision !== null ? Long.fromValue(object.revision) : Long.UZERO;
    return message;
  }

};

function createBaseQueryWithdrawalPlanResponse(): QueryWithdrawalPlanResponse {
  return {
    plan: undefined
  };
}

export const QueryWithdrawalPlanResponse = {
  encode(message: QueryWithdrawalPlanResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.plan !== undefined) {
      WithdrawalPlanView.encode(message.plan, writer.uint32(10).fork()).ldelim();
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryWithdrawalPlanResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryWithdrawalPlanResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.plan = WithdrawalPlanView.decode(reader, reader.uint32());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryWithdrawalPlanResponse>): QueryWithdrawalPlanResponse {
    const message = createBaseQueryWithdrawalPlanResponse();
    message.plan = object.plan !== undefined && object.plan !== null ? WithdrawalPlanView.fromPartial(object.plan) : undefined;
    return message;
  }

};

function createBaseQueryWithdrawalInputRequest(): QueryWithdrawalInputRequest {
  return {
    txid: new Uint8Array(),
    vout: 0
  };
}

export const QueryWithdrawalInputRequest = {
  encode(message: QueryWithdrawalInputRequest, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.txid.length !== 0) {
      writer.uint32(10).bytes(message.txid);
    }

    if (message.vout !== 0) {
      writer.uint32(16).uint32(message.vout);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryWithdrawalInputRequest {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryWithdrawalInputRequest();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.txid = reader.bytes();
          break;

        case 2:
          message.vout = reader.uint32();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryWithdrawalInputRequest>): QueryWithdrawalInputRequest {
    const message = createBaseQueryWithdrawalInputRequest();
    message.txid = object.txid ?? new Uint8Array();
    message.vout = object.vout ?? 0;
    return message;
  }

};

function createBaseQueryWithdrawalInputResponse(): QueryWithdrawalInputResponse {
  return {
    reserved: false,
    requestId: new Uint8Array(),
    planId: new Uint8Array(),
    revision: Long.UZERO
  };
}

export const QueryWithdrawalInputResponse = {
  encode(message: QueryWithdrawalInputResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.reserved === true) {
      writer.uint32(8).bool(message.reserved);
    }

    if (message.requestId.length !== 0) {
      writer.uint32(18).bytes(message.requestId);
    }

    if (message.planId.length !== 0) {
      writer.uint32(26).bytes(message.planId);
    }

    if (!message.revision.isZero()) {
      writer.uint32(32).uint64(message.revision);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryWithdrawalInputResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryWithdrawalInputResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.reserved = reader.bool();
          break;

        case 2:
          message.requestId = reader.bytes();
          break;

        case 3:
          message.planId = reader.bytes();
          break;

        case 4:
          message.revision = (reader.uint64() as Long);
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryWithdrawalInputResponse>): QueryWithdrawalInputResponse {
    const message = createBaseQueryWithdrawalInputResponse();
    message.reserved = object.reserved ?? false;
    message.requestId = object.requestId ?? new Uint8Array();
    message.planId = object.planId ?? new Uint8Array();
    message.revision = object.revision !== undefined && object.revision !== null ? Long.fromValue(object.revision) : Long.UZERO;
    return message;
  }

};

function createBaseMsgAuthorizeWithdrawal(): MsgAuthorizeWithdrawal {
  return {
    sender: "",
    requestId: new Uint8Array(),
    planId: new Uint8Array()
  };
}

export const MsgAuthorizeWithdrawal = {
  encode(message: MsgAuthorizeWithdrawal, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.sender !== "") {
      writer.uint32(10).string(message.sender);
    }

    if (message.requestId.length !== 0) {
      writer.uint32(18).bytes(message.requestId);
    }

    if (message.planId.length !== 0) {
      writer.uint32(26).bytes(message.planId);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgAuthorizeWithdrawal {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgAuthorizeWithdrawal();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.sender = reader.string();
          break;

        case 2:
          message.requestId = reader.bytes();
          break;

        case 3:
          message.planId = reader.bytes();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgAuthorizeWithdrawal>): MsgAuthorizeWithdrawal {
    const message = createBaseMsgAuthorizeWithdrawal();
    message.sender = object.sender ?? "";
    message.requestId = object.requestId ?? new Uint8Array();
    message.planId = object.planId ?? new Uint8Array();
    return message;
  }

};

function createBaseMsgAuthorizeWithdrawalResponse(): MsgAuthorizeWithdrawalResponse {
  return {
    permitJson: new Uint8Array()
  };
}

export const MsgAuthorizeWithdrawalResponse = {
  encode(message: MsgAuthorizeWithdrawalResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.permitJson.length !== 0) {
      writer.uint32(10).bytes(message.permitJson);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgAuthorizeWithdrawalResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgAuthorizeWithdrawalResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.permitJson = reader.bytes();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgAuthorizeWithdrawalResponse>): MsgAuthorizeWithdrawalResponse {
    const message = createBaseMsgAuthorizeWithdrawalResponse();
    message.permitJson = object.permitJson ?? new Uint8Array();
    return message;
  }

};

function createBaseMsgStartWithdrawalSignAttempt(): MsgStartWithdrawalSignAttempt {
  return {
    sender: "",
    permitId: new Uint8Array(),
    signers: []
  };
}

export const MsgStartWithdrawalSignAttempt = {
  encode(message: MsgStartWithdrawalSignAttempt, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.sender !== "") {
      writer.uint32(10).string(message.sender);
    }

    if (message.permitId.length !== 0) {
      writer.uint32(18).bytes(message.permitId);
    }

    writer.uint32(26).fork();

    for (const v of message.signers) {
      writer.uint32(v);
    }

    writer.ldelim();
    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgStartWithdrawalSignAttempt {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgStartWithdrawalSignAttempt();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.sender = reader.string();
          break;

        case 2:
          message.permitId = reader.bytes();
          break;

        case 3:
          if ((tag & 7) === 2) {
            const end2 = reader.uint32() + reader.pos;

            while (reader.pos < end2) {
              message.signers.push(reader.uint32());
            }
          } else {
            message.signers.push(reader.uint32());
          }

          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgStartWithdrawalSignAttempt>): MsgStartWithdrawalSignAttempt {
    const message = createBaseMsgStartWithdrawalSignAttempt();
    message.sender = object.sender ?? "";
    message.permitId = object.permitId ?? new Uint8Array();
    message.signers = object.signers?.map(e => e) || [];
    return message;
  }

};

function createBaseMsgStartWithdrawalSignAttemptResponse(): MsgStartWithdrawalSignAttemptResponse {
  return {
    attemptJson: new Uint8Array()
  };
}

export const MsgStartWithdrawalSignAttemptResponse = {
  encode(message: MsgStartWithdrawalSignAttemptResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.attemptJson.length !== 0) {
      writer.uint32(10).bytes(message.attemptJson);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgStartWithdrawalSignAttemptResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgStartWithdrawalSignAttemptResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.attemptJson = reader.bytes();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgStartWithdrawalSignAttemptResponse>): MsgStartWithdrawalSignAttemptResponse {
    const message = createBaseMsgStartWithdrawalSignAttemptResponse();
    message.attemptJson = object.attemptJson ?? new Uint8Array();
    return message;
  }

};

function createBaseMsgSubmitWithdrawalSignature(): MsgSubmitWithdrawalSignature {
  return {
    sender: "",
    permitId: new Uint8Array(),
    signedTx: new Uint8Array()
  };
}

export const MsgSubmitWithdrawalSignature = {
  encode(message: MsgSubmitWithdrawalSignature, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.sender !== "") {
      writer.uint32(10).string(message.sender);
    }

    if (message.permitId.length !== 0) {
      writer.uint32(18).bytes(message.permitId);
    }

    if (message.signedTx.length !== 0) {
      writer.uint32(26).bytes(message.signedTx);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgSubmitWithdrawalSignature {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgSubmitWithdrawalSignature();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.sender = reader.string();
          break;

        case 2:
          message.permitId = reader.bytes();
          break;

        case 3:
          message.signedTx = reader.bytes();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgSubmitWithdrawalSignature>): MsgSubmitWithdrawalSignature {
    const message = createBaseMsgSubmitWithdrawalSignature();
    message.sender = object.sender ?? "";
    message.permitId = object.permitId ?? new Uint8Array();
    message.signedTx = object.signedTx ?? new Uint8Array();
    return message;
  }

};

function createBaseMsgSubmitWithdrawalSignatureResponse(): MsgSubmitWithdrawalSignatureResponse {
  return {
    signedJson: new Uint8Array()
  };
}

export const MsgSubmitWithdrawalSignatureResponse = {
  encode(message: MsgSubmitWithdrawalSignatureResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.signedJson.length !== 0) {
      writer.uint32(10).bytes(message.signedJson);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgSubmitWithdrawalSignatureResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgSubmitWithdrawalSignatureResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.signedJson = reader.bytes();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgSubmitWithdrawalSignatureResponse>): MsgSubmitWithdrawalSignatureResponse {
    const message = createBaseMsgSubmitWithdrawalSignatureResponse();
    message.signedJson = object.signedJson ?? new Uint8Array();
    return message;
  }

};

function createBaseQueryWithdrawalPermitRequest(): QueryWithdrawalPermitRequest {
  return {
    requestId: new Uint8Array()
  };
}

export const QueryWithdrawalPermitRequest = {
  encode(message: QueryWithdrawalPermitRequest, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.requestId.length !== 0) {
      writer.uint32(10).bytes(message.requestId);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryWithdrawalPermitRequest {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryWithdrawalPermitRequest();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.requestId = reader.bytes();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryWithdrawalPermitRequest>): QueryWithdrawalPermitRequest {
    const message = createBaseQueryWithdrawalPermitRequest();
    message.requestId = object.requestId ?? new Uint8Array();
    return message;
  }

};

function createBaseQueryWithdrawalPermitResponse(): QueryWithdrawalPermitResponse {
  return {
    permitJson: new Uint8Array()
  };
}

export const QueryWithdrawalPermitResponse = {
  encode(message: QueryWithdrawalPermitResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.permitJson.length !== 0) {
      writer.uint32(10).bytes(message.permitJson);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryWithdrawalPermitResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryWithdrawalPermitResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.permitJson = reader.bytes();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryWithdrawalPermitResponse>): QueryWithdrawalPermitResponse {
    const message = createBaseQueryWithdrawalPermitResponse();
    message.permitJson = object.permitJson ?? new Uint8Array();
    return message;
  }

};

function createBaseQueryWithdrawalSignAttemptRequest(): QueryWithdrawalSignAttemptRequest {
  return {
    permitId: new Uint8Array()
  };
}

export const QueryWithdrawalSignAttemptRequest = {
  encode(message: QueryWithdrawalSignAttemptRequest, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.permitId.length !== 0) {
      writer.uint32(10).bytes(message.permitId);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryWithdrawalSignAttemptRequest {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryWithdrawalSignAttemptRequest();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.permitId = reader.bytes();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryWithdrawalSignAttemptRequest>): QueryWithdrawalSignAttemptRequest {
    const message = createBaseQueryWithdrawalSignAttemptRequest();
    message.permitId = object.permitId ?? new Uint8Array();
    return message;
  }

};

function createBaseQueryWithdrawalSignAttemptResponse(): QueryWithdrawalSignAttemptResponse {
  return {
    attemptJson: new Uint8Array()
  };
}

export const QueryWithdrawalSignAttemptResponse = {
  encode(message: QueryWithdrawalSignAttemptResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.attemptJson.length !== 0) {
      writer.uint32(10).bytes(message.attemptJson);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryWithdrawalSignAttemptResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryWithdrawalSignAttemptResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.attemptJson = reader.bytes();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryWithdrawalSignAttemptResponse>): QueryWithdrawalSignAttemptResponse {
    const message = createBaseQueryWithdrawalSignAttemptResponse();
    message.attemptJson = object.attemptJson ?? new Uint8Array();
    return message;
  }

};

function createBaseQueryWithdrawalSignedRequest(): QueryWithdrawalSignedRequest {
  return {
    permitId: new Uint8Array()
  };
}

export const QueryWithdrawalSignedRequest = {
  encode(message: QueryWithdrawalSignedRequest, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.permitId.length !== 0) {
      writer.uint32(10).bytes(message.permitId);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryWithdrawalSignedRequest {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryWithdrawalSignedRequest();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.permitId = reader.bytes();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryWithdrawalSignedRequest>): QueryWithdrawalSignedRequest {
    const message = createBaseQueryWithdrawalSignedRequest();
    message.permitId = object.permitId ?? new Uint8Array();
    return message;
  }

};

function createBaseQueryWithdrawalSignedResponse(): QueryWithdrawalSignedResponse {
  return {
    signedJson: new Uint8Array()
  };
}

export const QueryWithdrawalSignedResponse = {
  encode(message: QueryWithdrawalSignedResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.signedJson.length !== 0) {
      writer.uint32(10).bytes(message.signedJson);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryWithdrawalSignedResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryWithdrawalSignedResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.signedJson = reader.bytes();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryWithdrawalSignedResponse>): QueryWithdrawalSignedResponse {
    const message = createBaseQueryWithdrawalSignedResponse();
    message.signedJson = object.signedJson ?? new Uint8Array();
    return message;
  }

};

function createBaseMsgSettleWithdrawalPayment(): MsgSettleWithdrawalPayment {
  return {
    sender: "",
    permitId: new Uint8Array(),
    rawTx: new Uint8Array(),
    blockHash: new Uint8Array(),
    txIndex: 0,
    merkleSiblings: []
  };
}

export const MsgSettleWithdrawalPayment = {
  encode(message: MsgSettleWithdrawalPayment, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.sender !== "") {
      writer.uint32(10).string(message.sender);
    }

    if (message.permitId.length !== 0) {
      writer.uint32(18).bytes(message.permitId);
    }

    if (message.rawTx.length !== 0) {
      writer.uint32(26).bytes(message.rawTx);
    }

    if (message.blockHash.length !== 0) {
      writer.uint32(34).bytes(message.blockHash);
    }

    if (message.txIndex !== 0) {
      writer.uint32(40).uint32(message.txIndex);
    }

    for (const v of message.merkleSiblings) {
      writer.uint32(50).bytes(v!);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgSettleWithdrawalPayment {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgSettleWithdrawalPayment();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.sender = reader.string();
          break;

        case 2:
          message.permitId = reader.bytes();
          break;

        case 3:
          message.rawTx = reader.bytes();
          break;

        case 4:
          message.blockHash = reader.bytes();
          break;

        case 5:
          message.txIndex = reader.uint32();
          break;

        case 6:
          message.merkleSiblings.push(reader.bytes());
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgSettleWithdrawalPayment>): MsgSettleWithdrawalPayment {
    const message = createBaseMsgSettleWithdrawalPayment();
    message.sender = object.sender ?? "";
    message.permitId = object.permitId ?? new Uint8Array();
    message.rawTx = object.rawTx ?? new Uint8Array();
    message.blockHash = object.blockHash ?? new Uint8Array();
    message.txIndex = object.txIndex ?? 0;
    message.merkleSiblings = object.merkleSiblings?.map(e => e) || [];
    return message;
  }

};

function createBaseMsgSettleWithdrawalPaymentResponse(): MsgSettleWithdrawalPaymentResponse {
  return {
    includedOnly: false,
    displaced: false
  };
}

export const MsgSettleWithdrawalPaymentResponse = {
  encode(message: MsgSettleWithdrawalPaymentResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.includedOnly === true) {
      writer.uint32(8).bool(message.includedOnly);
    }

    if (message.displaced === true) {
      writer.uint32(16).bool(message.displaced);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): MsgSettleWithdrawalPaymentResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseMsgSettleWithdrawalPaymentResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.includedOnly = reader.bool();
          break;

        case 2:
          message.displaced = reader.bool();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<MsgSettleWithdrawalPaymentResponse>): MsgSettleWithdrawalPaymentResponse {
    const message = createBaseMsgSettleWithdrawalPaymentResponse();
    message.includedOnly = object.includedOnly ?? false;
    message.displaced = object.displaced ?? false;
    return message;
  }

};

function createBaseQueryWithdrawalSettlementRequest(): QueryWithdrawalSettlementRequest {
  return {
    permitId: new Uint8Array()
  };
}

export const QueryWithdrawalSettlementRequest = {
  encode(message: QueryWithdrawalSettlementRequest, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.permitId.length !== 0) {
      writer.uint32(10).bytes(message.permitId);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryWithdrawalSettlementRequest {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryWithdrawalSettlementRequest();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.permitId = reader.bytes();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryWithdrawalSettlementRequest>): QueryWithdrawalSettlementRequest {
    const message = createBaseQueryWithdrawalSettlementRequest();
    message.permitId = object.permitId ?? new Uint8Array();
    return message;
  }

};

function createBaseQueryWithdrawalSettlementResponse(): QueryWithdrawalSettlementResponse {
  return {
    phase: "",
    displaced: false
  };
}

export const QueryWithdrawalSettlementResponse = {
  encode(message: QueryWithdrawalSettlementResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.phase !== "") {
      writer.uint32(10).string(message.phase);
    }

    if (message.displaced === true) {
      writer.uint32(16).bool(message.displaced);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryWithdrawalSettlementResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryWithdrawalSettlementResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.phase = reader.string();
          break;

        case 2:
          message.displaced = reader.bool();
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryWithdrawalSettlementResponse>): QueryWithdrawalSettlementResponse {
    const message = createBaseQueryWithdrawalSettlementResponse();
    message.phase = object.phase ?? "";
    message.displaced = object.displaced ?? false;
    return message;
  }

};

function createBaseQueryUserOperationReadinessRequest(): QueryUserOperationReadinessRequest {
  return {};
}

export const QueryUserOperationReadinessRequest = {
  encode(_: QueryUserOperationReadinessRequest, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryUserOperationReadinessRequest {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryUserOperationReadinessRequest();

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

  fromPartial(_: DeepPartial<QueryUserOperationReadinessRequest>): QueryUserOperationReadinessRequest {
    const message = createBaseQueryUserOperationReadinessRequest();
    return message;
  }

};

function createBaseQueryUserOperationReadinessResponse(): QueryUserOperationReadinessResponse {
  return {
    chainId: "",
    height: Long.ZERO,
    addressRootReady: false,
    addressRootReason: "",
    redemptionFenceReady: false,
    redemptionFenceReason: "",
    minimumDepositSat: Long.UZERO
  };
}

export const QueryUserOperationReadinessResponse = {
  encode(message: QueryUserOperationReadinessResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.chainId !== "") {
      writer.uint32(10).string(message.chainId);
    }

    if (!message.height.isZero()) {
      writer.uint32(16).int64(message.height);
    }

    if (message.addressRootReady === true) {
      writer.uint32(24).bool(message.addressRootReady);
    }

    if (message.addressRootReason !== "") {
      writer.uint32(34).string(message.addressRootReason);
    }

    if (message.redemptionFenceReady === true) {
      writer.uint32(40).bool(message.redemptionFenceReady);
    }

    if (message.redemptionFenceReason !== "") {
      writer.uint32(50).string(message.redemptionFenceReason);
    }

    if (!message.minimumDepositSat.isZero()) {
      writer.uint32(56).uint64(message.minimumDepositSat);
    }

    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): QueryUserOperationReadinessResponse {
    const reader = input instanceof _m0.Reader ? input : new _m0.Reader(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseQueryUserOperationReadinessResponse();

    while (reader.pos < end) {
      const tag = reader.uint32();

      switch (tag >>> 3) {
        case 1:
          message.chainId = reader.string();
          break;

        case 2:
          message.height = (reader.int64() as Long);
          break;

        case 3:
          message.addressRootReady = reader.bool();
          break;

        case 4:
          message.addressRootReason = reader.string();
          break;

        case 5:
          message.redemptionFenceReady = reader.bool();
          break;

        case 6:
          message.redemptionFenceReason = reader.string();
          break;

        case 7:
          message.minimumDepositSat = (reader.uint64() as Long);
          break;

        default:
          reader.skipType(tag & 7);
          break;
      }
    }

    return message;
  },

  fromPartial(object: DeepPartial<QueryUserOperationReadinessResponse>): QueryUserOperationReadinessResponse {
    const message = createBaseQueryUserOperationReadinessResponse();
    message.chainId = object.chainId ?? "";
    message.height = object.height !== undefined && object.height !== null ? Long.fromValue(object.height) : Long.ZERO;
    message.addressRootReady = object.addressRootReady ?? false;
    message.addressRootReason = object.addressRootReason ?? "";
    message.redemptionFenceReady = object.redemptionFenceReady ?? false;
    message.redemptionFenceReason = object.redemptionFenceReason ?? "";
    message.minimumDepositSat = object.minimumDepositSat !== undefined && object.minimumDepositSat !== null ? Long.fromValue(object.minimumDepositSat) : Long.UZERO;
    return message;
  }

};