import { Rpc } from "../../helpers";
import * as _m0 from "protobufjs/minimal";
import { QueryClient, createProtobufRpcClient } from "@cosmjs/stargate";
import { QueryUserOperationReadinessRequest, QueryUserOperationReadinessResponse, QueryWithdrawalPaymentCandidatesRequest, QueryWithdrawalPaymentCandidatesResponse, QueryWithdrawalPermitRequest, QueryWithdrawalPermitResponse, QueryWithdrawalSignAttemptRequest, QueryWithdrawalSignAttemptResponse, QueryWithdrawalSignedRequest, QueryWithdrawalSignedResponse, QueryWithdrawalSettlementRequest, QueryWithdrawalSettlementResponse, QueryWithdrawalParamsRequest, QueryWithdrawalParamsResponse, QueryWithdrawalRequest, QueryWithdrawalResponse, QueryWithdrawalsRequest, QueryWithdrawalsResponse, QueryWithdrawalPlanRequest, QueryWithdrawalPlanResponse, QueryWithdrawalInputRequest, QueryWithdrawalInputResponse, QueryRegistryManifestV2Request, QueryRegistryManifestV2Response, QueryRegistryRevisionsV2Request, QueryRegistryRevisionsV2Response, QueryTSSAddressPolicyRequest, QueryTSSAddressPolicyResponse, QueryTSSStateRequest, QueryTSSStateResponse, QueryDepositClassificationRequest, QueryDepositClassificationResponse, QueryCreditRequest, QueryCreditResponse, QueryReserveSummaryRequest, QueryReserveSummaryResponse, QuerySourceRequest, QuerySourceResponse, QueryJournalRequest, QueryJournalResponse, QueryStatusRequest, QueryStatusResponse, QueryHeaderRequest, QueryHeaderResponse, QueryDepositAddressRequest, QueryDepositAddressResponse, QueryLookupScriptRequest, QueryLookupScriptResponse, QueryRegistrySnapshotRequest, QueryRegistrySnapshotResponse, QueryRegistryChangesRequest, QueryRegistryChangesResponse, QueryTxEvidenceRequest, QueryTxEvidenceResponse } from "./btcbridge";
/** Query exposes bounded header state, never asset issuance permission. */

export interface Query {
  /** UserOperationReadiness exposes existing root/fence checks, not execution approval. */
  userOperationReadiness(request?: QueryUserOperationReadinessRequest): Promise<QueryUserOperationReadinessResponse>;
  withdrawalPaymentCandidates(request: QueryWithdrawalPaymentCandidatesRequest): Promise<QueryWithdrawalPaymentCandidatesResponse>;
  withdrawalPermit(request: QueryWithdrawalPermitRequest): Promise<QueryWithdrawalPermitResponse>;
  withdrawalSignAttempt(request: QueryWithdrawalSignAttemptRequest): Promise<QueryWithdrawalSignAttemptResponse>;
  withdrawalSigned(request: QueryWithdrawalSignedRequest): Promise<QueryWithdrawalSignedResponse>;
  withdrawalSettlement(request: QueryWithdrawalSettlementRequest): Promise<QueryWithdrawalSettlementResponse>;
  withdrawalParams(request?: QueryWithdrawalParamsRequest): Promise<QueryWithdrawalParamsResponse>;
  withdrawal(request: QueryWithdrawalRequest): Promise<QueryWithdrawalResponse>;
  withdrawals(request: QueryWithdrawalsRequest): Promise<QueryWithdrawalsResponse>;
  withdrawalPlan(request: QueryWithdrawalPlanRequest): Promise<QueryWithdrawalPlanResponse>;
  withdrawalInput(request: QueryWithdrawalInputRequest): Promise<QueryWithdrawalInputResponse>;
  registryManifestV2(request?: QueryRegistryManifestV2Request): Promise<QueryRegistryManifestV2Response>;
  registryRevisionsV2(request: QueryRegistryRevisionsV2Request): Promise<QueryRegistryRevisionsV2Response>;
  tSSAddressPolicy(request?: QueryTSSAddressPolicyRequest): Promise<QueryTSSAddressPolicyResponse>;
  tSSState(request: QueryTSSStateRequest): Promise<QueryTSSStateResponse>;
  /** DepositClassification previews rules without granting issuance authority. */

  depositClassification(request: QueryDepositClassificationRequest): Promise<QueryDepositClassificationResponse>;
  /** Credit returns the immutable record for one permanent outpoint. */

  credit(request: QueryCreditRequest): Promise<QueryCreditResponse>;
  /** ReserveSummary reports book accounting, not independent physical reserves. */

  reserveSummary(request?: QueryReserveSummaryRequest): Promise<QueryReserveSummaryResponse>;
  /** Source returns one auditable book contribution. */

  source(request: QuerySourceRequest): Promise<QuerySourceResponse>;
  /** Journal returns a bounded range of immutable journal entries. */

  journal(request: QueryJournalRequest): Promise<QueryJournalResponse>;
  /** Status reports params, the selected tip and header readiness. */

  status(request?: QueryStatusRequest): Promise<QueryStatusResponse>;
  /** Header returns an audit header by its raw Bitcoin hash bytes. */

  header(request: QueryHeaderRequest): Promise<QueryHeaderResponse>;
  /** DepositAddress returns current-height ownership and guarded safety state. */

  depositAddress(request: QueryDepositAddressRequest): Promise<QueryDepositAddressResponse>;
  /** LookupScript resolves exact registered script bytes at the query height. */

  lookupScript(request: QueryLookupScriptRequest): Promise<QueryLookupScriptResponse>;
  /** RegistrySnapshot returns a bounded page at one committed SDK height. */

  registrySnapshot(request: QueryRegistrySnapshotRequest): Promise<QueryRegistrySnapshotResponse>;
  /** RegistryChanges returns a complete registration interval, not safety events. */

  registryChanges(request: QueryRegistryChangesRequest): Promise<QueryRegistryChangesResponse>;
  /** TxEvidence returns a bounded historical candidate and current chain status. */

  txEvidence(request: QueryTxEvidenceRequest): Promise<QueryTxEvidenceResponse>;
}
export class QueryClientImpl implements Query {
  private readonly rpc: Rpc;

  constructor(rpc: Rpc) {
    this.rpc = rpc;
    this.userOperationReadiness = this.userOperationReadiness.bind(this);
    this.withdrawalPaymentCandidates = this.withdrawalPaymentCandidates.bind(this);
    this.withdrawalPermit = this.withdrawalPermit.bind(this);
    this.withdrawalSignAttempt = this.withdrawalSignAttempt.bind(this);
    this.withdrawalSigned = this.withdrawalSigned.bind(this);
    this.withdrawalSettlement = this.withdrawalSettlement.bind(this);
    this.withdrawalParams = this.withdrawalParams.bind(this);
    this.withdrawal = this.withdrawal.bind(this);
    this.withdrawals = this.withdrawals.bind(this);
    this.withdrawalPlan = this.withdrawalPlan.bind(this);
    this.withdrawalInput = this.withdrawalInput.bind(this);
    this.registryManifestV2 = this.registryManifestV2.bind(this);
    this.registryRevisionsV2 = this.registryRevisionsV2.bind(this);
    this.tSSAddressPolicy = this.tSSAddressPolicy.bind(this);
    this.tSSState = this.tSSState.bind(this);
    this.depositClassification = this.depositClassification.bind(this);
    this.credit = this.credit.bind(this);
    this.reserveSummary = this.reserveSummary.bind(this);
    this.source = this.source.bind(this);
    this.journal = this.journal.bind(this);
    this.status = this.status.bind(this);
    this.header = this.header.bind(this);
    this.depositAddress = this.depositAddress.bind(this);
    this.lookupScript = this.lookupScript.bind(this);
    this.registrySnapshot = this.registrySnapshot.bind(this);
    this.registryChanges = this.registryChanges.bind(this);
    this.txEvidence = this.txEvidence.bind(this);
  }

  userOperationReadiness(request: QueryUserOperationReadinessRequest = {}): Promise<QueryUserOperationReadinessResponse> {
    const data = QueryUserOperationReadinessRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Query", "UserOperationReadiness", data);
    return promise.then(data => QueryUserOperationReadinessResponse.decode(new _m0.Reader(data)));
  }

  withdrawalPaymentCandidates(request: QueryWithdrawalPaymentCandidatesRequest): Promise<QueryWithdrawalPaymentCandidatesResponse> {
    const data = QueryWithdrawalPaymentCandidatesRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Query", "WithdrawalPaymentCandidates", data);
    return promise.then(data => QueryWithdrawalPaymentCandidatesResponse.decode(new _m0.Reader(data)));
  }

  withdrawalPermit(request: QueryWithdrawalPermitRequest): Promise<QueryWithdrawalPermitResponse> {
    const data = QueryWithdrawalPermitRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Query", "WithdrawalPermit", data);
    return promise.then(data => QueryWithdrawalPermitResponse.decode(new _m0.Reader(data)));
  }

  withdrawalSignAttempt(request: QueryWithdrawalSignAttemptRequest): Promise<QueryWithdrawalSignAttemptResponse> {
    const data = QueryWithdrawalSignAttemptRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Query", "WithdrawalSignAttempt", data);
    return promise.then(data => QueryWithdrawalSignAttemptResponse.decode(new _m0.Reader(data)));
  }

  withdrawalSigned(request: QueryWithdrawalSignedRequest): Promise<QueryWithdrawalSignedResponse> {
    const data = QueryWithdrawalSignedRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Query", "WithdrawalSigned", data);
    return promise.then(data => QueryWithdrawalSignedResponse.decode(new _m0.Reader(data)));
  }

  withdrawalSettlement(request: QueryWithdrawalSettlementRequest): Promise<QueryWithdrawalSettlementResponse> {
    const data = QueryWithdrawalSettlementRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Query", "WithdrawalSettlement", data);
    return promise.then(data => QueryWithdrawalSettlementResponse.decode(new _m0.Reader(data)));
  }

  withdrawalParams(request: QueryWithdrawalParamsRequest = {}): Promise<QueryWithdrawalParamsResponse> {
    const data = QueryWithdrawalParamsRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Query", "WithdrawalParams", data);
    return promise.then(data => QueryWithdrawalParamsResponse.decode(new _m0.Reader(data)));
  }

  withdrawal(request: QueryWithdrawalRequest): Promise<QueryWithdrawalResponse> {
    const data = QueryWithdrawalRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Query", "Withdrawal", data);
    return promise.then(data => QueryWithdrawalResponse.decode(new _m0.Reader(data)));
  }

  withdrawals(request: QueryWithdrawalsRequest): Promise<QueryWithdrawalsResponse> {
    const data = QueryWithdrawalsRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Query", "Withdrawals", data);
    return promise.then(data => QueryWithdrawalsResponse.decode(new _m0.Reader(data)));
  }

  withdrawalPlan(request: QueryWithdrawalPlanRequest): Promise<QueryWithdrawalPlanResponse> {
    const data = QueryWithdrawalPlanRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Query", "WithdrawalPlan", data);
    return promise.then(data => QueryWithdrawalPlanResponse.decode(new _m0.Reader(data)));
  }

  withdrawalInput(request: QueryWithdrawalInputRequest): Promise<QueryWithdrawalInputResponse> {
    const data = QueryWithdrawalInputRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Query", "WithdrawalInput", data);
    return promise.then(data => QueryWithdrawalInputResponse.decode(new _m0.Reader(data)));
  }

  registryManifestV2(request: QueryRegistryManifestV2Request = {}): Promise<QueryRegistryManifestV2Response> {
    const data = QueryRegistryManifestV2Request.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Query", "RegistryManifestV2", data);
    return promise.then(data => QueryRegistryManifestV2Response.decode(new _m0.Reader(data)));
  }

  registryRevisionsV2(request: QueryRegistryRevisionsV2Request): Promise<QueryRegistryRevisionsV2Response> {
    const data = QueryRegistryRevisionsV2Request.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Query", "RegistryRevisionsV2", data);
    return promise.then(data => QueryRegistryRevisionsV2Response.decode(new _m0.Reader(data)));
  }

  tSSAddressPolicy(request: QueryTSSAddressPolicyRequest = {}): Promise<QueryTSSAddressPolicyResponse> {
    const data = QueryTSSAddressPolicyRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Query", "TSSAddressPolicy", data);
    return promise.then(data => QueryTSSAddressPolicyResponse.decode(new _m0.Reader(data)));
  }

  tSSState(request: QueryTSSStateRequest): Promise<QueryTSSStateResponse> {
    const data = QueryTSSStateRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Query", "TSSState", data);
    return promise.then(data => QueryTSSStateResponse.decode(new _m0.Reader(data)));
  }

  depositClassification(request: QueryDepositClassificationRequest): Promise<QueryDepositClassificationResponse> {
    const data = QueryDepositClassificationRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Query", "DepositClassification", data);
    return promise.then(data => QueryDepositClassificationResponse.decode(new _m0.Reader(data)));
  }

  credit(request: QueryCreditRequest): Promise<QueryCreditResponse> {
    const data = QueryCreditRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Query", "Credit", data);
    return promise.then(data => QueryCreditResponse.decode(new _m0.Reader(data)));
  }

  reserveSummary(request: QueryReserveSummaryRequest = {}): Promise<QueryReserveSummaryResponse> {
    const data = QueryReserveSummaryRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Query", "ReserveSummary", data);
    return promise.then(data => QueryReserveSummaryResponse.decode(new _m0.Reader(data)));
  }

  source(request: QuerySourceRequest): Promise<QuerySourceResponse> {
    const data = QuerySourceRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Query", "Source", data);
    return promise.then(data => QuerySourceResponse.decode(new _m0.Reader(data)));
  }

  journal(request: QueryJournalRequest): Promise<QueryJournalResponse> {
    const data = QueryJournalRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Query", "Journal", data);
    return promise.then(data => QueryJournalResponse.decode(new _m0.Reader(data)));
  }

  status(request: QueryStatusRequest = {}): Promise<QueryStatusResponse> {
    const data = QueryStatusRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Query", "Status", data);
    return promise.then(data => QueryStatusResponse.decode(new _m0.Reader(data)));
  }

  header(request: QueryHeaderRequest): Promise<QueryHeaderResponse> {
    const data = QueryHeaderRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Query", "Header", data);
    return promise.then(data => QueryHeaderResponse.decode(new _m0.Reader(data)));
  }

  depositAddress(request: QueryDepositAddressRequest): Promise<QueryDepositAddressResponse> {
    const data = QueryDepositAddressRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Query", "DepositAddress", data);
    return promise.then(data => QueryDepositAddressResponse.decode(new _m0.Reader(data)));
  }

  lookupScript(request: QueryLookupScriptRequest): Promise<QueryLookupScriptResponse> {
    const data = QueryLookupScriptRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Query", "LookupScript", data);
    return promise.then(data => QueryLookupScriptResponse.decode(new _m0.Reader(data)));
  }

  registrySnapshot(request: QueryRegistrySnapshotRequest): Promise<QueryRegistrySnapshotResponse> {
    const data = QueryRegistrySnapshotRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Query", "RegistrySnapshot", data);
    return promise.then(data => QueryRegistrySnapshotResponse.decode(new _m0.Reader(data)));
  }

  registryChanges(request: QueryRegistryChangesRequest): Promise<QueryRegistryChangesResponse> {
    const data = QueryRegistryChangesRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Query", "RegistryChanges", data);
    return promise.then(data => QueryRegistryChangesResponse.decode(new _m0.Reader(data)));
  }

  txEvidence(request: QueryTxEvidenceRequest): Promise<QueryTxEvidenceResponse> {
    const data = QueryTxEvidenceRequest.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Query", "TxEvidence", data);
    return promise.then(data => QueryTxEvidenceResponse.decode(new _m0.Reader(data)));
  }

}
export const createRpcQueryExtension = (base: QueryClient) => {
  const rpc = createProtobufRpcClient(base);
  const queryService = new QueryClientImpl(rpc);
  return {
    userOperationReadiness(request?: QueryUserOperationReadinessRequest): Promise<QueryUserOperationReadinessResponse> {
      return queryService.userOperationReadiness(request);
    },

    withdrawalPaymentCandidates(request: QueryWithdrawalPaymentCandidatesRequest): Promise<QueryWithdrawalPaymentCandidatesResponse> {
      return queryService.withdrawalPaymentCandidates(request);
    },

    withdrawalPermit(request: QueryWithdrawalPermitRequest): Promise<QueryWithdrawalPermitResponse> {
      return queryService.withdrawalPermit(request);
    },

    withdrawalSignAttempt(request: QueryWithdrawalSignAttemptRequest): Promise<QueryWithdrawalSignAttemptResponse> {
      return queryService.withdrawalSignAttempt(request);
    },

    withdrawalSigned(request: QueryWithdrawalSignedRequest): Promise<QueryWithdrawalSignedResponse> {
      return queryService.withdrawalSigned(request);
    },

    withdrawalSettlement(request: QueryWithdrawalSettlementRequest): Promise<QueryWithdrawalSettlementResponse> {
      return queryService.withdrawalSettlement(request);
    },

    withdrawalParams(request?: QueryWithdrawalParamsRequest): Promise<QueryWithdrawalParamsResponse> {
      return queryService.withdrawalParams(request);
    },

    withdrawal(request: QueryWithdrawalRequest): Promise<QueryWithdrawalResponse> {
      return queryService.withdrawal(request);
    },

    withdrawals(request: QueryWithdrawalsRequest): Promise<QueryWithdrawalsResponse> {
      return queryService.withdrawals(request);
    },

    withdrawalPlan(request: QueryWithdrawalPlanRequest): Promise<QueryWithdrawalPlanResponse> {
      return queryService.withdrawalPlan(request);
    },

    withdrawalInput(request: QueryWithdrawalInputRequest): Promise<QueryWithdrawalInputResponse> {
      return queryService.withdrawalInput(request);
    },

    registryManifestV2(request?: QueryRegistryManifestV2Request): Promise<QueryRegistryManifestV2Response> {
      return queryService.registryManifestV2(request);
    },

    registryRevisionsV2(request: QueryRegistryRevisionsV2Request): Promise<QueryRegistryRevisionsV2Response> {
      return queryService.registryRevisionsV2(request);
    },

    tSSAddressPolicy(request?: QueryTSSAddressPolicyRequest): Promise<QueryTSSAddressPolicyResponse> {
      return queryService.tSSAddressPolicy(request);
    },

    tSSState(request: QueryTSSStateRequest): Promise<QueryTSSStateResponse> {
      return queryService.tSSState(request);
    },

    depositClassification(request: QueryDepositClassificationRequest): Promise<QueryDepositClassificationResponse> {
      return queryService.depositClassification(request);
    },

    credit(request: QueryCreditRequest): Promise<QueryCreditResponse> {
      return queryService.credit(request);
    },

    reserveSummary(request?: QueryReserveSummaryRequest): Promise<QueryReserveSummaryResponse> {
      return queryService.reserveSummary(request);
    },

    source(request: QuerySourceRequest): Promise<QuerySourceResponse> {
      return queryService.source(request);
    },

    journal(request: QueryJournalRequest): Promise<QueryJournalResponse> {
      return queryService.journal(request);
    },

    status(request?: QueryStatusRequest): Promise<QueryStatusResponse> {
      return queryService.status(request);
    },

    header(request: QueryHeaderRequest): Promise<QueryHeaderResponse> {
      return queryService.header(request);
    },

    depositAddress(request: QueryDepositAddressRequest): Promise<QueryDepositAddressResponse> {
      return queryService.depositAddress(request);
    },

    lookupScript(request: QueryLookupScriptRequest): Promise<QueryLookupScriptResponse> {
      return queryService.lookupScript(request);
    },

    registrySnapshot(request: QueryRegistrySnapshotRequest): Promise<QueryRegistrySnapshotResponse> {
      return queryService.registrySnapshot(request);
    },

    registryChanges(request: QueryRegistryChangesRequest): Promise<QueryRegistryChangesResponse> {
      return queryService.registryChanges(request);
    },

    txEvidence(request: QueryTxEvidenceRequest): Promise<QueryTxEvidenceResponse> {
      return queryService.txEvidence(request);
    }

  };
};