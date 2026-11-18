import { Rpc } from "../../helpers";
import * as _m0 from "protobufjs/minimal";
import { MsgCreateAsset, MsgCreateAssetResponse, MsgUpdateAssetPolicy, MsgUpdateAssetPolicyResponse } from "./tx";
/** Msg defines the Msg service. */

export interface Msg {
  /** CreateAsset registers an asset and its initial policy. */
  createAsset(request: MsgCreateAsset): Promise<MsgCreateAssetResponse>;
  /** UpdateAssetPolicy updates the mutable policy for an existing asset. */

  updateAssetPolicy(request: MsgUpdateAssetPolicy): Promise<MsgUpdateAssetPolicyResponse>;
}
export class MsgClientImpl implements Msg {
  private readonly rpc: Rpc;

  constructor(rpc: Rpc) {
    this.rpc = rpc;
    this.createAsset = this.createAsset.bind(this);
    this.updateAssetPolicy = this.updateAssetPolicy.bind(this);
  }

  createAsset(request: MsgCreateAsset): Promise<MsgCreateAssetResponse> {
    const data = MsgCreateAsset.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.assets.Msg", "CreateAsset", data);
    return promise.then(data => MsgCreateAssetResponse.decode(new _m0.Reader(data)));
  }

  updateAssetPolicy(request: MsgUpdateAssetPolicy): Promise<MsgUpdateAssetPolicyResponse> {
    const data = MsgUpdateAssetPolicy.encode(request).finish();
    const promise = this.rpc.request("dydxprotocol.assets.Msg", "UpdateAssetPolicy", data);
    return promise.then(data => MsgUpdateAssetPolicyResponse.decode(new _m0.Reader(data)));
  }

}