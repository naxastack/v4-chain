import { Rpc } from "../../helpers";
import * as _m0 from "protobufjs/minimal";
import { MsgCreateSubaccount, MsgCreateSubaccountResponse } from "./tx";
/** Msg defines the subaccounts transaction service. */

export interface Msg {
  /** CreateSubaccount creates a FUNDING or SPOT subaccount for the signer. */
  createSubaccount(request: MsgCreateSubaccount): Promise<MsgCreateSubaccountResponse>;
}
export class MsgClientImpl implements Msg {
  private readonly rpc: Rpc;

  constructor(rpc: Rpc) {
    this.rpc = rpc;
    this.createSubaccount = this.createSubaccount.bind(this);
  }

  createSubaccount(request: MsgCreateSubaccount): Promise<MsgCreateSubaccountResponse> {
    const data = MsgCreateSubaccount.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.subaccounts.Msg", "CreateSubaccount", data);
    return promise.then(data => MsgCreateSubaccountResponse.decode(new _m0.Reader(data)));
  }

}