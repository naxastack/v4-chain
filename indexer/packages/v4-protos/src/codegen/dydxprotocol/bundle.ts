import * as _5 from "./accountplus/accountplus";
import * as _6 from "./accountplus/genesis";
import * as _7 from "./accountplus/models";
import * as _8 from "./accountplus/params";
import * as _9 from "./accountplus/query";
import * as _10 from "./accountplus/tx";
import * as _11 from "./affiliates/affiliates";
import * as _12 from "./affiliates/genesis";
import * as _13 from "./affiliates/query";
import * as _14 from "./affiliates/tx";
import * as _15 from "./assets/asset_policy";
import * as _16 from "./assets/asset";
import * as _17 from "./assets/genesis";
import * as _18 from "./assets/query";
import * as _19 from "./assets/tx";
import * as _20 from "./blocktime/blocktime";
import * as _21 from "./blocktime/genesis";
import * as _22 from "./blocktime/params";
import * as _23 from "./blocktime/query";
import * as _24 from "./blocktime/tx";
import * as _25 from "./bridge/bridge_event_info";
import * as _26 from "./bridge/bridge_event";
import * as _27 from "./bridge/genesis";
import * as _28 from "./bridge/params";
import * as _29 from "./bridge/query";
import * as _30 from "./bridge/tx";
import * as _31 from "./btcbridge/btcbridge";
import * as _32 from "./btcregistry/registry";
import * as _33 from "./clob/block_rate_limit_config";
import * as _34 from "./clob/clob_pair";
import * as _35 from "./clob/equity_tier_limit_config";
import * as _36 from "./clob/finalize_block";
import * as _37 from "./clob/genesis";
import * as _38 from "./clob/liquidations_config";
import * as _39 from "./clob/liquidations";
import * as _40 from "./clob/matches";
import * as _41 from "./clob/mev";
import * as _42 from "./clob/operation";
import * as _43 from "./clob/order_removals";
import * as _44 from "./clob/order";
import * as _45 from "./clob/process_proposer_matches_events";
import * as _46 from "./clob/query";
import * as _47 from "./clob/spot_resource_params";
import * as _48 from "./clob/stateful_spot_reservation";
import * as _49 from "./clob/streaming";
import * as _50 from "./clob/tx";
import * as _51 from "./daemons/bridge/bridge";
import * as _52 from "./daemons/liquidation/liquidation";
import * as _53 from "./daemons/pricefeed/price_feed";
import * as _54 from "./delaymsg/block_message_ids";
import * as _55 from "./delaymsg/delayed_message";
import * as _56 from "./delaymsg/genesis";
import * as _57 from "./delaymsg/query";
import * as _58 from "./delaymsg/tx";
import * as _59 from "./epochs/epoch_info";
import * as _60 from "./epochs/genesis";
import * as _61 from "./epochs/query";
import * as _62 from "./feetiers/genesis";
import * as _63 from "./feetiers/params";
import * as _64 from "./feetiers/per_market_fee_discount";
import * as _65 from "./feetiers/query";
import * as _66 from "./feetiers/staking_tier";
import * as _67 from "./feetiers/tx";
import * as _68 from "./govplus/genesis";
import * as _69 from "./govplus/query";
import * as _70 from "./govplus/tx";
import * as _71 from "./indexer/btc/v1/events";
import * as _72 from "./indexer/events/events";
import * as _73 from "./indexer/indexer_manager/event";
import * as _74 from "./indexer/off_chain_updates/off_chain_updates";
import * as _75 from "./indexer/protocol/v1/clob";
import * as _76 from "./indexer/protocol/v1/perpetual";
import * as _77 from "./indexer/protocol/v1/subaccount";
import * as _78 from "./indexer/protocol/v1/vault";
import * as _79 from "./indexer/redis/redis_order";
import * as _80 from "./indexer/shared/removal_reason";
import * as _81 from "./indexer/socks/messages";
import * as _82 from "./indexer/spot/v1/events";
import * as _83 from "./listing/genesis";
import * as _84 from "./listing/params";
import * as _85 from "./listing/query";
import * as _86 from "./listing/tx";
import * as _87 from "./perpetuals/genesis";
import * as _88 from "./perpetuals/params";
import * as _89 from "./perpetuals/perpetual";
import * as _90 from "./perpetuals/query";
import * as _91 from "./perpetuals/tx";
import * as _92 from "./prices/genesis";
import * as _93 from "./prices/market_param";
import * as _94 from "./prices/market_price";
import * as _95 from "./prices/query";
import * as _96 from "./prices/streaming";
import * as _97 from "./prices/tx";
import * as _98 from "./ratelimit/capacity";
import * as _99 from "./ratelimit/genesis";
import * as _100 from "./ratelimit/limit_params";
import * as _101 from "./ratelimit/pending_send_packet";
import * as _102 from "./ratelimit/query";
import * as _103 from "./ratelimit/tx";
import * as _104 from "./revshare/genesis";
import * as _105 from "./revshare/params";
import * as _106 from "./revshare/query";
import * as _107 from "./revshare/revshare";
import * as _108 from "./revshare/tx";
import * as _109 from "./rewards/genesis";
import * as _110 from "./rewards/params";
import * as _111 from "./rewards/query";
import * as _112 from "./rewards/reward_share";
import * as _113 from "./rewards/tx";
import * as _114 from "./sending/genesis";
import * as _115 from "./sending/query";
import * as _116 from "./sending/transfer";
import * as _117 from "./sending/tx";
import * as _118 from "./stats/genesis";
import * as _119 from "./stats/params";
import * as _120 from "./stats/query";
import * as _121 from "./stats/stats";
import * as _122 from "./stats/tx";
import * as _123 from "./subaccounts/asset_position";
import * as _124 from "./subaccounts/genesis";
import * as _125 from "./subaccounts/leverage";
import * as _126 from "./subaccounts/perpetual_position";
import * as _127 from "./subaccounts/query";
import * as _128 from "./subaccounts/streaming";
import * as _129 from "./subaccounts/subaccount";
import * as _130 from "./subaccounts/tx";
import * as _131 from "./vault/genesis";
import * as _132 from "./vault/params";
import * as _133 from "./vault/query";
import * as _134 from "./vault/share";
import * as _135 from "./vault/tx";
import * as _136 from "./vault/vault";
import * as _137 from "./vest/genesis";
import * as _138 from "./vest/query";
import * as _139 from "./vest/tx";
import * as _140 from "./vest/vest_entry";
import * as _149 from "./accountplus/query.lcd";
import * as _150 from "./affiliates/query.lcd";
import * as _151 from "./assets/query.lcd";
import * as _152 from "./blocktime/query.lcd";
import * as _153 from "./bridge/query.lcd";
import * as _154 from "./btcbridge/btcbridge.lcd";
import * as _155 from "./clob/query.lcd";
import * as _156 from "./delaymsg/query.lcd";
import * as _157 from "./epochs/query.lcd";
import * as _158 from "./feetiers/query.lcd";
import * as _159 from "./listing/query.lcd";
import * as _160 from "./perpetuals/query.lcd";
import * as _161 from "./prices/query.lcd";
import * as _162 from "./ratelimit/query.lcd";
import * as _163 from "./revshare/query.lcd";
import * as _164 from "./rewards/query.lcd";
import * as _165 from "./stats/query.lcd";
import * as _166 from "./subaccounts/query.lcd";
import * as _167 from "./vault/query.lcd";
import * as _168 from "./vest/query.lcd";
import * as _169 from "./accountplus/query.rpc.Query";
import * as _170 from "./affiliates/query.rpc.Query";
import * as _171 from "./assets/query.rpc.Query";
import * as _172 from "./blocktime/query.rpc.Query";
import * as _173 from "./bridge/query.rpc.Query";
import * as _174 from "./btcbridge/btcbridge.rpc.Query";
import * as _175 from "./clob/query.rpc.Query";
import * as _176 from "./delaymsg/query.rpc.Query";
import * as _177 from "./epochs/query.rpc.Query";
import * as _178 from "./feetiers/query.rpc.Query";
import * as _179 from "./govplus/query.rpc.Query";
import * as _180 from "./listing/query.rpc.Query";
import * as _181 from "./perpetuals/query.rpc.Query";
import * as _182 from "./prices/query.rpc.Query";
import * as _183 from "./ratelimit/query.rpc.Query";
import * as _184 from "./revshare/query.rpc.Query";
import * as _185 from "./rewards/query.rpc.Query";
import * as _186 from "./sending/query.rpc.Query";
import * as _187 from "./stats/query.rpc.Query";
import * as _188 from "./subaccounts/query.rpc.Query";
import * as _189 from "./vault/query.rpc.Query";
import * as _190 from "./vest/query.rpc.Query";
import * as _191 from "./accountplus/tx.rpc.msg";
import * as _192 from "./affiliates/tx.rpc.msg";
import * as _193 from "./assets/tx.rpc.msg";
import * as _194 from "./blocktime/tx.rpc.msg";
import * as _195 from "./bridge/tx.rpc.msg";
import * as _196 from "./btcbridge/btcbridge.rpc.msg";
import * as _197 from "./clob/tx.rpc.msg";
import * as _198 from "./delaymsg/tx.rpc.msg";
import * as _199 from "./feetiers/tx.rpc.msg";
import * as _200 from "./govplus/tx.rpc.msg";
import * as _201 from "./listing/tx.rpc.msg";
import * as _202 from "./perpetuals/tx.rpc.msg";
import * as _203 from "./prices/tx.rpc.msg";
import * as _204 from "./ratelimit/tx.rpc.msg";
import * as _205 from "./revshare/tx.rpc.msg";
import * as _206 from "./rewards/tx.rpc.msg";
import * as _207 from "./sending/tx.rpc.msg";
import * as _208 from "./stats/tx.rpc.msg";
import * as _209 from "./subaccounts/tx.rpc.msg";
import * as _210 from "./vault/tx.rpc.msg";
import * as _211 from "./vest/tx.rpc.msg";
import * as _212 from "./lcd";
import * as _213 from "./rpc.query";
import * as _214 from "./rpc.tx";
export namespace dydxprotocol {
  export const accountplus = { ..._5,
    ..._6,
    ..._7,
    ..._8,
    ..._9,
    ..._10,
    ..._149,
    ..._169,
    ..._191
  };
  export const affiliates = { ..._11,
    ..._12,
    ..._13,
    ..._14,
    ..._150,
    ..._170,
    ..._192
  };
  export const assets = { ..._15,
    ..._16,
    ..._17,
    ..._18,
    ..._19,
    ..._151,
    ..._171,
    ..._193
  };
  export const blocktime = { ..._20,
    ..._21,
    ..._22,
    ..._23,
    ..._24,
    ..._152,
    ..._172,
    ..._194
  };
  export const bridge = { ..._25,
    ..._26,
    ..._27,
    ..._28,
    ..._29,
    ..._30,
    ..._153,
    ..._173,
    ..._195
  };
  export const btcbridge = { ..._31,
    ..._154,
    ..._174,
    ..._196
  };
  export const btcregistry = { ..._32
  };
  export const clob = { ..._33,
    ..._34,
    ..._35,
    ..._36,
    ..._37,
    ..._38,
    ..._39,
    ..._40,
    ..._41,
    ..._42,
    ..._43,
    ..._44,
    ..._45,
    ..._46,
    ..._47,
    ..._48,
    ..._49,
    ..._50,
    ..._155,
    ..._175,
    ..._197
  };
  export namespace daemons {
    export const bridge = { ..._51
    };
    export const liquidation = { ..._52
    };
    export const pricefeed = { ..._53
    };
  }
  export const delaymsg = { ..._54,
    ..._55,
    ..._56,
    ..._57,
    ..._58,
    ..._156,
    ..._176,
    ..._198
  };
  export const epochs = { ..._59,
    ..._60,
    ..._61,
    ..._157,
    ..._177
  };
  export const feetiers = { ..._62,
    ..._63,
    ..._64,
    ..._65,
    ..._66,
    ..._67,
    ..._158,
    ..._178,
    ..._199
  };
  export const govplus = { ..._68,
    ..._69,
    ..._70,
    ..._179,
    ..._200
  };
  export namespace indexer {
    export namespace btc {
      export const v1 = { ..._71
      };
    }
    export const events = { ..._72
    };
    export const indexer_manager = { ..._73
    };
    export const off_chain_updates = { ..._74
    };
    export namespace protocol {
      export const v1 = { ..._75,
        ..._76,
        ..._77,
        ..._78
      };
    }
    export const redis = { ..._79
    };
    export const shared = { ..._80
    };
    export const socks = { ..._81
    };
    export namespace spot {
      export const v1 = { ..._82
      };
    }
  }
  export const listing = { ..._83,
    ..._84,
    ..._85,
    ..._86,
    ..._159,
    ..._180,
    ..._201
  };
  export const perpetuals = { ..._87,
    ..._88,
    ..._89,
    ..._90,
    ..._91,
    ..._160,
    ..._181,
    ..._202
  };
  export const prices = { ..._92,
    ..._93,
    ..._94,
    ..._95,
    ..._96,
    ..._97,
    ..._161,
    ..._182,
    ..._203
  };
  export const ratelimit = { ..._98,
    ..._99,
    ..._100,
    ..._101,
    ..._102,
    ..._103,
    ..._162,
    ..._183,
    ..._204
  };
  export const revshare = { ..._104,
    ..._105,
    ..._106,
    ..._107,
    ..._108,
    ..._163,
    ..._184,
    ..._205
  };
  export const rewards = { ..._109,
    ..._110,
    ..._111,
    ..._112,
    ..._113,
    ..._164,
    ..._185,
    ..._206
  };
  export const sending = { ..._114,
    ..._115,
    ..._116,
    ..._117,
    ..._186,
    ..._207
  };
  export const stats = { ..._118,
    ..._119,
    ..._120,
    ..._121,
    ..._122,
    ..._165,
    ..._187,
    ..._208
  };
  export const subaccounts = { ..._123,
    ..._124,
    ..._125,
    ..._126,
    ..._127,
    ..._128,
    ..._129,
    ..._130,
    ..._166,
    ..._188,
    ..._209
  };
  export const vault = { ..._131,
    ..._132,
    ..._133,
    ..._134,
    ..._135,
    ..._136,
    ..._167,
    ..._189,
    ..._210
  };
  export const vest = { ..._137,
    ..._138,
    ..._139,
    ..._140,
    ..._168,
    ..._190,
    ..._211
  };
  export const ClientFactory = { ..._212,
    ..._213,
    ..._214
  };
}