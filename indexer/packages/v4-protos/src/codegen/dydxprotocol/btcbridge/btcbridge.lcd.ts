import { setPaginationParams } from "../../helpers";
import { LCDClient } from "@osmonauts/lcd";
import { QueryUserOperationReadinessRequest, QueryUserOperationReadinessResponseSDKType, QueryWithdrawalPaymentCandidatesRequest, QueryWithdrawalPaymentCandidatesResponseSDKType, QueryWithdrawalPermitRequest, QueryWithdrawalPermitResponseSDKType, QueryWithdrawalSignAttemptRequest, QueryWithdrawalSignAttemptResponseSDKType, QueryWithdrawalSignedRequest, QueryWithdrawalSignedResponseSDKType, QueryWithdrawalSettlementRequest, QueryWithdrawalSettlementResponseSDKType, QueryWithdrawalParamsRequest, QueryWithdrawalParamsResponseSDKType, QueryWithdrawalRequest, QueryWithdrawalResponseSDKType, QueryWithdrawalsRequest, QueryWithdrawalsResponseSDKType, QueryWithdrawalPlanRequest, QueryWithdrawalPlanResponseSDKType, QueryWithdrawalInputRequest, QueryWithdrawalInputResponseSDKType, QueryRegistryManifestV2Request, QueryRegistryManifestV2ResponseSDKType, QueryRegistryRevisionsV2Request, QueryRegistryRevisionsV2ResponseSDKType, QueryTSSAddressPolicyRequest, QueryTSSAddressPolicyResponseSDKType, QueryTSSStateRequest, QueryTSSStateResponseSDKType, QueryDepositClassificationRequest, QueryDepositClassificationResponseSDKType, QueryCreditRequest, QueryCreditResponseSDKType, QueryReserveSummaryRequest, QueryReserveSummaryResponseSDKType, QuerySourceRequest, QuerySourceResponseSDKType, QueryJournalRequest, QueryJournalResponseSDKType, QueryStatusRequest, QueryStatusResponseSDKType, QueryHeaderRequest, QueryHeaderResponseSDKType, QueryDepositAddressRequest, QueryDepositAddressResponseSDKType, QueryLookupScriptRequest, QueryLookupScriptResponseSDKType, QueryRegistrySnapshotRequest, QueryRegistrySnapshotResponseSDKType, QueryRegistryChangesRequest, QueryRegistryChangesResponseSDKType, QueryTxEvidenceRequest, QueryTxEvidenceResponseSDKType } from "./btcbridge";
export class LCDQueryClient {
  req: LCDClient;

  constructor({
    requestClient
  }: {
    requestClient: LCDClient;
  }) {
    this.req = requestClient;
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
  /* UserOperationReadiness exposes existing root/fence checks, not execution approval. */


  async userOperationReadiness(_params: QueryUserOperationReadinessRequest = {}): Promise<QueryUserOperationReadinessResponseSDKType> {
    const endpoint = `naxa/btcbridge/v1/user-operation-readiness`;
    return await this.req.get<QueryUserOperationReadinessResponseSDKType>(endpoint);
  }
  /* WithdrawalPaymentCandidates */


  async withdrawalPaymentCandidates(params: QueryWithdrawalPaymentCandidatesRequest): Promise<QueryWithdrawalPaymentCandidatesResponseSDKType> {
    const options: any = {
      params: {}
    };

    if (typeof params?.limit !== "undefined") {
      options.params.limit = params.limit;
    }

    if (typeof params?.pageKey !== "undefined") {
      options.params.page_key = params.pageKey;
    }

    const endpoint = `naxa/btcbridge/v1/withdrawal/payment-candidates`;
    return await this.req.get<QueryWithdrawalPaymentCandidatesResponseSDKType>(endpoint, options);
  }
  /* WithdrawalPermit */


  async withdrawalPermit(params: QueryWithdrawalPermitRequest): Promise<QueryWithdrawalPermitResponseSDKType> {
    const options: any = {
      params: {}
    };

    if (typeof params?.requestId !== "undefined") {
      options.params.request_id = params.requestId;
    }

    const endpoint = `naxa/btcbridge/v1/withdrawal/permit`;
    return await this.req.get<QueryWithdrawalPermitResponseSDKType>(endpoint, options);
  }
  /* WithdrawalSignAttempt */


  async withdrawalSignAttempt(params: QueryWithdrawalSignAttemptRequest): Promise<QueryWithdrawalSignAttemptResponseSDKType> {
    const options: any = {
      params: {}
    };

    if (typeof params?.permitId !== "undefined") {
      options.params.permit_id = params.permitId;
    }

    const endpoint = `naxa/btcbridge/v1/withdrawal/sign-attempt`;
    return await this.req.get<QueryWithdrawalSignAttemptResponseSDKType>(endpoint, options);
  }
  /* WithdrawalSigned */


  async withdrawalSigned(params: QueryWithdrawalSignedRequest): Promise<QueryWithdrawalSignedResponseSDKType> {
    const options: any = {
      params: {}
    };

    if (typeof params?.permitId !== "undefined") {
      options.params.permit_id = params.permitId;
    }

    const endpoint = `naxa/btcbridge/v1/withdrawal/signed`;
    return await this.req.get<QueryWithdrawalSignedResponseSDKType>(endpoint, options);
  }
  /* WithdrawalSettlement */


  async withdrawalSettlement(params: QueryWithdrawalSettlementRequest): Promise<QueryWithdrawalSettlementResponseSDKType> {
    const options: any = {
      params: {}
    };

    if (typeof params?.permitId !== "undefined") {
      options.params.permit_id = params.permitId;
    }

    const endpoint = `naxa/btcbridge/v1/withdrawal/settlement`;
    return await this.req.get<QueryWithdrawalSettlementResponseSDKType>(endpoint, options);
  }
  /* WithdrawalParams */


  async withdrawalParams(_params: QueryWithdrawalParamsRequest = {}): Promise<QueryWithdrawalParamsResponseSDKType> {
    const endpoint = `naxa/btcbridge/v1/withdrawal/withdrawalparams`;
    return await this.req.get<QueryWithdrawalParamsResponseSDKType>(endpoint);
  }
  /* Withdrawal */


  async withdrawal(params: QueryWithdrawalRequest): Promise<QueryWithdrawalResponseSDKType> {
    const options: any = {
      params: {}
    };

    if (typeof params?.requestId !== "undefined") {
      options.params.request_id = params.requestId;
    }

    const endpoint = `naxa/btcbridge/v1/withdrawal/withdrawal`;
    return await this.req.get<QueryWithdrawalResponseSDKType>(endpoint, options);
  }
  /* Withdrawals */


  async withdrawals(params: QueryWithdrawalsRequest): Promise<QueryWithdrawalsResponseSDKType> {
    const options: any = {
      params: {}
    };

    if (typeof params?.owner !== "undefined") {
      options.params.owner = params.owner;
    }

    if (typeof params?.limit !== "undefined") {
      options.params.limit = params.limit;
    }

    if (typeof params?.pageKey !== "undefined") {
      options.params.page_key = params.pageKey;
    }

    const endpoint = `naxa/btcbridge/v1/withdrawal/withdrawals`;
    return await this.req.get<QueryWithdrawalsResponseSDKType>(endpoint, options);
  }
  /* WithdrawalPlan */


  async withdrawalPlan(params: QueryWithdrawalPlanRequest): Promise<QueryWithdrawalPlanResponseSDKType> {
    const options: any = {
      params: {}
    };

    if (typeof params?.requestId !== "undefined") {
      options.params.request_id = params.requestId;
    }

    if (typeof params?.revision !== "undefined") {
      options.params.revision = params.revision;
    }

    const endpoint = `naxa/btcbridge/v1/withdrawal/withdrawalplan`;
    return await this.req.get<QueryWithdrawalPlanResponseSDKType>(endpoint, options);
  }
  /* WithdrawalInput */


  async withdrawalInput(params: QueryWithdrawalInputRequest): Promise<QueryWithdrawalInputResponseSDKType> {
    const options: any = {
      params: {}
    };

    if (typeof params?.txid !== "undefined") {
      options.params.txid = params.txid;
    }

    if (typeof params?.vout !== "undefined") {
      options.params.vout = params.vout;
    }

    const endpoint = `naxa/btcbridge/v1/withdrawal/withdrawalinput`;
    return await this.req.get<QueryWithdrawalInputResponseSDKType>(endpoint, options);
  }
  /* RegistryManifestV2 */


  async registryManifestV2(_params: QueryRegistryManifestV2Request = {}): Promise<QueryRegistryManifestV2ResponseSDKType> {
    const endpoint = `naxa/btcbridge/v2/registry-manifest`;
    return await this.req.get<QueryRegistryManifestV2ResponseSDKType>(endpoint);
  }
  /* RegistryRevisionsV2 */


  async registryRevisionsV2(params: QueryRegistryRevisionsV2Request): Promise<QueryRegistryRevisionsV2ResponseSDKType> {
    const options: any = {
      params: {}
    };

    if (typeof params?.snapshot !== "undefined") {
      options.params.snapshot = params.snapshot;
    }

    if (typeof params?.afterRevision !== "undefined") {
      options.params.after_revision = params.afterRevision;
    }

    if (typeof params?.limit !== "undefined") {
      options.params.limit = params.limit;
    }

    const endpoint = `naxa/btcbridge/v2/registry-revisions`;
    return await this.req.get<QueryRegistryRevisionsV2ResponseSDKType>(endpoint, options);
  }
  /* TSSAddressPolicy */


  async tSSAddressPolicy(_params: QueryTSSAddressPolicyRequest = {}): Promise<QueryTSSAddressPolicyResponseSDKType> {
    const endpoint = `naxa/btcbridge/v2/tss-address-policy`;
    return await this.req.get<QueryTSSAddressPolicyResponseSDKType>(endpoint);
  }
  /* TSSState */


  async tSSState(params: QueryTSSStateRequest): Promise<QueryTSSStateResponseSDKType> {
    const options: any = {
      params: {}
    };

    if (typeof params?.walletId !== "undefined") {
      options.params.wallet_id = params.walletId;
    }

    if (typeof params?.taskId !== "undefined") {
      options.params.task_id = params.taskId;
    }

    if (typeof params?.afterSequence !== "undefined") {
      options.params.after_sequence = params.afterSequence;
    }

    const endpoint = `naxa/btcbridge/v1/tss-state`;
    return await this.req.get<QueryTSSStateResponseSDKType>(endpoint, options);
  }
  /* DepositClassification previews rules without granting issuance authority. */


  async depositClassification(params: QueryDepositClassificationRequest): Promise<QueryDepositClassificationResponseSDKType> {
    const options: any = {
      params: {}
    };

    if (typeof params?.txRef !== "undefined") {
      options.params.tx_ref = params.txRef;
    }

    if (typeof params?.prevoutRefs !== "undefined") {
      options.params.prevout_refs = params.prevoutRefs;
    }

    const endpoint = `naxa/btcbridge/v1/deposit-classification`;
    return await this.req.get<QueryDepositClassificationResponseSDKType>(endpoint, options);
  }
  /* Credit returns the immutable record for one permanent outpoint. */


  async credit(params: QueryCreditRequest): Promise<QueryCreditResponseSDKType> {
    const options: any = {
      params: {}
    };

    if (typeof params?.bitcoinGenesis !== "undefined") {
      options.params.bitcoin_genesis = params.bitcoinGenesis;
    }

    if (typeof params?.txid !== "undefined") {
      options.params.txid = params.txid;
    }

    if (typeof params?.vout !== "undefined") {
      options.params.vout = params.vout;
    }

    const endpoint = `naxa/btcbridge/v1/credit`;
    return await this.req.get<QueryCreditResponseSDKType>(endpoint, options);
  }
  /* ReserveSummary reports book accounting, not independent physical reserves. */


  async reserveSummary(_params: QueryReserveSummaryRequest = {}): Promise<QueryReserveSummaryResponseSDKType> {
    const endpoint = `naxa/btcbridge/v1/reserve-summary`;
    return await this.req.get<QueryReserveSummaryResponseSDKType>(endpoint);
  }
  /* Source returns one auditable book contribution. */


  async source(params: QuerySourceRequest): Promise<QuerySourceResponseSDKType> {
    const options: any = {
      params: {}
    };

    if (typeof params?.bitcoinGenesis !== "undefined") {
      options.params.bitcoin_genesis = params.bitcoinGenesis;
    }

    if (typeof params?.txid !== "undefined") {
      options.params.txid = params.txid;
    }

    if (typeof params?.vout !== "undefined") {
      options.params.vout = params.vout;
    }

    const endpoint = `naxa/btcbridge/v1/source`;
    return await this.req.get<QuerySourceResponseSDKType>(endpoint, options);
  }
  /* Journal returns a bounded range of immutable journal entries. */


  async journal(params: QueryJournalRequest): Promise<QueryJournalResponseSDKType> {
    const options: any = {
      params: {}
    };

    if (typeof params?.afterId !== "undefined") {
      options.params.after_id = params.afterId;
    }

    if (typeof params?.limit !== "undefined") {
      options.params.limit = params.limit;
    }

    const endpoint = `naxa/btcbridge/v1/journal`;
    return await this.req.get<QueryJournalResponseSDKType>(endpoint, options);
  }
  /* Status reports params, the selected tip and header readiness. */


  async status(_params: QueryStatusRequest = {}): Promise<QueryStatusResponseSDKType> {
    const endpoint = `naxa/btcbridge/v1/status`;
    return await this.req.get<QueryStatusResponseSDKType>(endpoint);
  }
  /* Header returns an audit header by its raw Bitcoin hash bytes. */


  async header(params: QueryHeaderRequest): Promise<QueryHeaderResponseSDKType> {
    const options: any = {
      params: {}
    };

    if (typeof params?.hash !== "undefined") {
      options.params.hash = params.hash;
    }

    const endpoint = `naxa/btcbridge/v1/header`;
    return await this.req.get<QueryHeaderResponseSDKType>(endpoint, options);
  }
  /* DepositAddress returns current-height ownership and guarded safety state. */


  async depositAddress(params: QueryDepositAddressRequest): Promise<QueryDepositAddressResponseSDKType> {
    const options: any = {
      params: {}
    };

    if (typeof params?.recipient !== "undefined") {
      options.params.recipient = params.recipient;
    }

    if (typeof params?.network !== "undefined") {
      options.params.network = params.network;
    }

    const endpoint = `naxa/btcbridge/v1/deposit-address`;
    return await this.req.get<QueryDepositAddressResponseSDKType>(endpoint, options);
  }
  /* LookupScript resolves exact registered script bytes at the query height. */


  async lookupScript(params: QueryLookupScriptRequest): Promise<QueryLookupScriptResponseSDKType> {
    const options: any = {
      params: {}
    };

    if (typeof params?.script !== "undefined") {
      options.params.script = params.script;
    }

    if (typeof params?.network !== "undefined") {
      options.params.network = params.network;
    }

    if (typeof params?.snapshot !== "undefined") {
      options.params.snapshot = params.snapshot;
    }

    const endpoint = `naxa/btcbridge/v1/lookup-script`;
    return await this.req.get<QueryLookupScriptResponseSDKType>(endpoint, options);
  }
  /* RegistrySnapshot returns a bounded page at one committed SDK height. */


  async registrySnapshot(params: QueryRegistrySnapshotRequest): Promise<QueryRegistrySnapshotResponseSDKType> {
    const options: any = {
      params: {}
    };

    if (typeof params?.snapshot !== "undefined") {
      options.params.snapshot = params.snapshot;
    }

    if (typeof params?.pagination !== "undefined") {
      setPaginationParams(options, params.pagination);
    }

    const endpoint = `naxa/btcbridge/v1/registry-snapshot`;
    return await this.req.get<QueryRegistrySnapshotResponseSDKType>(endpoint, options);
  }
  /* RegistryChanges returns a complete registration interval, not safety events. */


  async registryChanges(params: QueryRegistryChangesRequest): Promise<QueryRegistryChangesResponseSDKType> {
    const options: any = {
      params: {}
    };

    if (typeof params?.snapshot !== "undefined") {
      options.params.snapshot = params.snapshot;
    }

    if (typeof params?.afterVersion !== "undefined") {
      options.params.after_version = params.afterVersion;
    }

    if (typeof params?.toVersion !== "undefined") {
      options.params.to_version = params.toVersion;
    }

    if (typeof params?.pagination !== "undefined") {
      setPaginationParams(options, params.pagination);
    }

    const endpoint = `naxa/btcbridge/v1/registry-changes`;
    return await this.req.get<QueryRegistryChangesResponseSDKType>(endpoint, options);
  }
  /* TxEvidence returns a bounded historical candidate and current chain status. */


  async txEvidence(params: QueryTxEvidenceRequest): Promise<QueryTxEvidenceResponseSDKType> {
    const options: any = {
      params: {}
    };

    if (typeof params?.network !== "undefined") {
      options.params.network = params.network;
    }

    if (typeof params?.ref !== "undefined") {
      options.params.ref = params.ref;
    }

    const endpoint = `naxa/btcbridge/v1/tx-evidence`;
    return await this.req.get<QueryTxEvidenceResponseSDKType>(endpoint, options);
  }

}