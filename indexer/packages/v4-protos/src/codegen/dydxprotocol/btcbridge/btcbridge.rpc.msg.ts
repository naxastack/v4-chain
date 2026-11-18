import { Rpc } from "../../helpers";
import * as _m0 from "protobufjs/minimal";
import { MsgConfigureWithdrawalParams, MsgConfigureWithdrawalParamsResponse, MsgAuthorizeWithdrawal, MsgAuthorizeWithdrawalResponse, MsgStartWithdrawalSignAttempt, MsgStartWithdrawalSignAttemptResponse, MsgSubmitWithdrawalSignature, MsgSubmitWithdrawalSignatureResponse, MsgRequestWithdrawal, MsgRequestWithdrawalResponse, MsgProposeWithdrawalPlan, MsgProposeWithdrawalPlanResponse, MsgRevokeWithdrawalPlan, MsgRevokeWithdrawalPlanResponse, MsgCancelWithdrawal, MsgCancelWithdrawalResponse, MsgProposeTSSConfig, MsgProposeTSSConfigResponse, MsgAuthorizeTSSCeremony, MsgAuthorizeTSSCeremonyResponse, MsgSubmitTSSActivation, MsgSubmitTSSActivationResponse, MsgCancelTSSCeremony, MsgCancelTSSCeremonyResponse, MsgAuthorizeTSSRecovery, MsgAuthorizeTSSRecoveryResponse, MsgSubmitHeaders, MsgSubmitHeadersResponse, MsgConfigureTSSAddressPolicy, MsgConfigureTSSAddressPolicyResponse, MsgFinalizeDerivedDepositAddress, MsgFinalizeDerivedDepositAddressResponse, MsgRequestDepositAddress, MsgRequestDepositAddressResponse, MsgFinalizeDepositAddress, MsgFinalizeDepositAddressResponse, MsgSubmitTxEvidence, MsgSubmitTxEvidenceResponse, MsgSettleWithdrawalPayment, MsgSettleWithdrawalPaymentResponse, MsgCreditDeposit, MsgCreditDepositResponse } from "./btcbridge";
/** Msg submits paid, signed header batches without granting mint authority. */

export interface Msg {
  configureWithdrawalParams(request: MsgConfigureWithdrawalParams): Promise<MsgConfigureWithdrawalParamsResponse>;
  authorizeWithdrawal(request: MsgAuthorizeWithdrawal): Promise<MsgAuthorizeWithdrawalResponse>;
  startWithdrawalSignAttempt(request: MsgStartWithdrawalSignAttempt): Promise<MsgStartWithdrawalSignAttemptResponse>;
  submitWithdrawalSignature(request: MsgSubmitWithdrawalSignature): Promise<MsgSubmitWithdrawalSignatureResponse>;
  requestWithdrawal(request: MsgRequestWithdrawal): Promise<MsgRequestWithdrawalResponse>;
  proposeWithdrawalPlan(request: MsgProposeWithdrawalPlan): Promise<MsgProposeWithdrawalPlanResponse>;
  revokeWithdrawalPlan(request: MsgRevokeWithdrawalPlan): Promise<MsgRevokeWithdrawalPlanResponse>;
  cancelWithdrawal(request: MsgCancelWithdrawal): Promise<MsgCancelWithdrawalResponse>;
  /** ProposeTSSConfig is executable only through the configured governance authority. */

  proposeTSSConfig(request: MsgProposeTSSConfig): Promise<MsgProposeTSSConfigResponse>;
  authorizeTSSCeremony(request: MsgAuthorizeTSSCeremony): Promise<MsgAuthorizeTSSCeremonyResponse>;
  submitTSSActivation(request: MsgSubmitTSSActivation): Promise<MsgSubmitTSSActivationResponse>;
  cancelTSSCeremony(request: MsgCancelTSSCeremony): Promise<MsgCancelTSSCeremonyResponse>;
  authorizeTSSRecovery(request: MsgAuthorizeTSSRecovery): Promise<MsgAuthorizeTSSRecoveryResponse>;
  /** SubmitHeaders validates headers and records selection or recovery atomically. */

  submitHeaders(request: MsgSubmitHeaders): Promise<MsgSubmitHeadersResponse>;
  configureTSSAddressPolicy(request: MsgConfigureTSSAddressPolicy): Promise<MsgConfigureTSSAddressPolicyResponse>;
  finalizeDerivedDepositAddress(request: MsgFinalizeDerivedDepositAddress): Promise<MsgFinalizeDerivedDepositAddressResponse>;
  /** RequestDepositAddress reserves the signing account's approved fixed path. */

  requestDepositAddress(request: MsgRequestDepositAddress): Promise<MsgRequestDepositAddressResponse>;
  /** FinalizeDepositAddress binds a request to verified public test evidence. */

  finalizeDepositAddress(request: MsgFinalizeDepositAddress): Promise<MsgFinalizeDepositAddressResponse>;
  /** SubmitTxEvidence stores inclusion candidates without issuing assets. */

  submitTxEvidence(request: MsgSubmitTxEvidence): Promise<MsgSubmitTxEvidenceResponse>;
  /** SettleWithdrawalPayment records inclusion or, at the current confirmation depth, settles one signed withdrawal. */

  settleWithdrawalPayment(request: MsgSettleWithdrawalPayment): Promise<MsgSettleWithdrawalPaymentResponse>;
  /** CreditDeposit issues only an authenticated external output to its owner. */

  creditDeposit(request: MsgCreditDeposit): Promise<MsgCreditDepositResponse>;
}
export class MsgClientImpl implements Msg {
  private readonly rpc: Rpc;

  constructor(rpc: Rpc) {
    this.rpc = rpc;
    this.configureWithdrawalParams = this.configureWithdrawalParams.bind(this);
    this.authorizeWithdrawal = this.authorizeWithdrawal.bind(this);
    this.startWithdrawalSignAttempt = this.startWithdrawalSignAttempt.bind(this);
    this.submitWithdrawalSignature = this.submitWithdrawalSignature.bind(this);
    this.requestWithdrawal = this.requestWithdrawal.bind(this);
    this.proposeWithdrawalPlan = this.proposeWithdrawalPlan.bind(this);
    this.revokeWithdrawalPlan = this.revokeWithdrawalPlan.bind(this);
    this.cancelWithdrawal = this.cancelWithdrawal.bind(this);
    this.proposeTSSConfig = this.proposeTSSConfig.bind(this);
    this.authorizeTSSCeremony = this.authorizeTSSCeremony.bind(this);
    this.submitTSSActivation = this.submitTSSActivation.bind(this);
    this.cancelTSSCeremony = this.cancelTSSCeremony.bind(this);
    this.authorizeTSSRecovery = this.authorizeTSSRecovery.bind(this);
    this.submitHeaders = this.submitHeaders.bind(this);
    this.configureTSSAddressPolicy = this.configureTSSAddressPolicy.bind(this);
    this.finalizeDerivedDepositAddress = this.finalizeDerivedDepositAddress.bind(this);
    this.requestDepositAddress = this.requestDepositAddress.bind(this);
    this.finalizeDepositAddress = this.finalizeDepositAddress.bind(this);
    this.submitTxEvidence = this.submitTxEvidence.bind(this);
    this.settleWithdrawalPayment = this.settleWithdrawalPayment.bind(this);
    this.creditDeposit = this.creditDeposit.bind(this);
  }

  configureWithdrawalParams(request: MsgConfigureWithdrawalParams): Promise<MsgConfigureWithdrawalParamsResponse> {
    const data = MsgConfigureWithdrawalParams.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Msg", "ConfigureWithdrawalParams", data);
    return promise.then(data => MsgConfigureWithdrawalParamsResponse.decode(new _m0.Reader(data)));
  }

  authorizeWithdrawal(request: MsgAuthorizeWithdrawal): Promise<MsgAuthorizeWithdrawalResponse> {
    const data = MsgAuthorizeWithdrawal.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Msg", "AuthorizeWithdrawal", data);
    return promise.then(data => MsgAuthorizeWithdrawalResponse.decode(new _m0.Reader(data)));
  }

  startWithdrawalSignAttempt(request: MsgStartWithdrawalSignAttempt): Promise<MsgStartWithdrawalSignAttemptResponse> {
    const data = MsgStartWithdrawalSignAttempt.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Msg", "StartWithdrawalSignAttempt", data);
    return promise.then(data => MsgStartWithdrawalSignAttemptResponse.decode(new _m0.Reader(data)));
  }

  submitWithdrawalSignature(request: MsgSubmitWithdrawalSignature): Promise<MsgSubmitWithdrawalSignatureResponse> {
    const data = MsgSubmitWithdrawalSignature.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Msg", "SubmitWithdrawalSignature", data);
    return promise.then(data => MsgSubmitWithdrawalSignatureResponse.decode(new _m0.Reader(data)));
  }

  requestWithdrawal(request: MsgRequestWithdrawal): Promise<MsgRequestWithdrawalResponse> {
    const data = MsgRequestWithdrawal.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Msg", "RequestWithdrawal", data);
    return promise.then(data => MsgRequestWithdrawalResponse.decode(new _m0.Reader(data)));
  }

  proposeWithdrawalPlan(request: MsgProposeWithdrawalPlan): Promise<MsgProposeWithdrawalPlanResponse> {
    const data = MsgProposeWithdrawalPlan.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Msg", "ProposeWithdrawalPlan", data);
    return promise.then(data => MsgProposeWithdrawalPlanResponse.decode(new _m0.Reader(data)));
  }

  revokeWithdrawalPlan(request: MsgRevokeWithdrawalPlan): Promise<MsgRevokeWithdrawalPlanResponse> {
    const data = MsgRevokeWithdrawalPlan.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Msg", "RevokeWithdrawalPlan", data);
    return promise.then(data => MsgRevokeWithdrawalPlanResponse.decode(new _m0.Reader(data)));
  }

  cancelWithdrawal(request: MsgCancelWithdrawal): Promise<MsgCancelWithdrawalResponse> {
    const data = MsgCancelWithdrawal.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Msg", "CancelWithdrawal", data);
    return promise.then(data => MsgCancelWithdrawalResponse.decode(new _m0.Reader(data)));
  }

  proposeTSSConfig(request: MsgProposeTSSConfig): Promise<MsgProposeTSSConfigResponse> {
    const data = MsgProposeTSSConfig.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Msg", "ProposeTSSConfig", data);
    return promise.then(data => MsgProposeTSSConfigResponse.decode(new _m0.Reader(data)));
  }

  authorizeTSSCeremony(request: MsgAuthorizeTSSCeremony): Promise<MsgAuthorizeTSSCeremonyResponse> {
    const data = MsgAuthorizeTSSCeremony.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Msg", "AuthorizeTSSCeremony", data);
    return promise.then(data => MsgAuthorizeTSSCeremonyResponse.decode(new _m0.Reader(data)));
  }

  submitTSSActivation(request: MsgSubmitTSSActivation): Promise<MsgSubmitTSSActivationResponse> {
    const data = MsgSubmitTSSActivation.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Msg", "SubmitTSSActivation", data);
    return promise.then(data => MsgSubmitTSSActivationResponse.decode(new _m0.Reader(data)));
  }

  cancelTSSCeremony(request: MsgCancelTSSCeremony): Promise<MsgCancelTSSCeremonyResponse> {
    const data = MsgCancelTSSCeremony.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Msg", "CancelTSSCeremony", data);
    return promise.then(data => MsgCancelTSSCeremonyResponse.decode(new _m0.Reader(data)));
  }

  authorizeTSSRecovery(request: MsgAuthorizeTSSRecovery): Promise<MsgAuthorizeTSSRecoveryResponse> {
    const data = MsgAuthorizeTSSRecovery.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Msg", "AuthorizeTSSRecovery", data);
    return promise.then(data => MsgAuthorizeTSSRecoveryResponse.decode(new _m0.Reader(data)));
  }

  submitHeaders(request: MsgSubmitHeaders): Promise<MsgSubmitHeadersResponse> {
    const data = MsgSubmitHeaders.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Msg", "SubmitHeaders", data);
    return promise.then(data => MsgSubmitHeadersResponse.decode(new _m0.Reader(data)));
  }

  configureTSSAddressPolicy(request: MsgConfigureTSSAddressPolicy): Promise<MsgConfigureTSSAddressPolicyResponse> {
    const data = MsgConfigureTSSAddressPolicy.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Msg", "ConfigureTSSAddressPolicy", data);
    return promise.then(data => MsgConfigureTSSAddressPolicyResponse.decode(new _m0.Reader(data)));
  }

  finalizeDerivedDepositAddress(request: MsgFinalizeDerivedDepositAddress): Promise<MsgFinalizeDerivedDepositAddressResponse> {
    const data = MsgFinalizeDerivedDepositAddress.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Msg", "FinalizeDerivedDepositAddress", data);
    return promise.then(data => MsgFinalizeDerivedDepositAddressResponse.decode(new _m0.Reader(data)));
  }

  requestDepositAddress(request: MsgRequestDepositAddress): Promise<MsgRequestDepositAddressResponse> {
    const data = MsgRequestDepositAddress.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Msg", "RequestDepositAddress", data);
    return promise.then(data => MsgRequestDepositAddressResponse.decode(new _m0.Reader(data)));
  }

  finalizeDepositAddress(request: MsgFinalizeDepositAddress): Promise<MsgFinalizeDepositAddressResponse> {
    const data = MsgFinalizeDepositAddress.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Msg", "FinalizeDepositAddress", data);
    return promise.then(data => MsgFinalizeDepositAddressResponse.decode(new _m0.Reader(data)));
  }

  submitTxEvidence(request: MsgSubmitTxEvidence): Promise<MsgSubmitTxEvidenceResponse> {
    const data = MsgSubmitTxEvidence.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Msg", "SubmitTxEvidence", data);
    return promise.then(data => MsgSubmitTxEvidenceResponse.decode(new _m0.Reader(data)));
  }

  settleWithdrawalPayment(request: MsgSettleWithdrawalPayment): Promise<MsgSettleWithdrawalPaymentResponse> {
    const data = MsgSettleWithdrawalPayment.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Msg", "SettleWithdrawalPayment", data);
    return promise.then(data => MsgSettleWithdrawalPaymentResponse.decode(new _m0.Reader(data)));
  }

  creditDeposit(request: MsgCreditDeposit): Promise<MsgCreditDepositResponse> {
    const data = MsgCreditDeposit.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.btcbridge.Msg", "CreditDeposit", data);
    return promise.then(data => MsgCreditDepositResponse.decode(new _m0.Reader(data)));
  }

}