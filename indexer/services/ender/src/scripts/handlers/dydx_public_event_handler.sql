CREATE OR REPLACE FUNCTION dydx_public_fill_order(ref jsonb,total numeric,eid bytea) RETURNS void AS $$
DECLARE previous spot_orders%ROWTYPE;
BEGIN
 SELECT * INTO previous FROM spot_orders WHERE owner=ref->'account'->>'owner' AND number=(ref->'account'->>'number')::bigint AND "clientId"=(ref->>'clientId')::bigint AND "orderFlags"=(ref->>'orderFlags')::bigint AND "clobPairId"=(ref->>'clobPairId')::bigint;
 IF NOT FOUND THEN RETURN; END IF;
 IF total>previous.quantums OR total<previous."totalFilled" THEN RAISE EXCEPTION 'Invalid cumulative order fill'; END IF;
 UPDATE spot_orders SET "totalFilled"=total,"remainingQuantums"=quantums-total,"lastEventId"=eid WHERE owner=previous.owner AND number=previous.number AND "clientId"=previous."clientId" AND "orderFlags"=previous."orderFlags" AND "clobPairId"=previous."clobPairId";
END;
$$ LANGUAGE plpgsql;
CREATE OR REPLACE FUNCTION dydx_require_public_account(a jsonb) RETURNS void AS $$
DECLARE kind int; stored int;
BEGIN
 IF a IS NULL OR coalesce(a->>'owner','')='' THEN RAISE EXCEPTION 'Missing account'; END IF;
 IF a->>'endpointKind' <> 'subaccount' THEN RETURN; END IF;
 kind = (a->>'accountType')::int;
 SELECT "accountType" INTO stored FROM spot_accounts WHERE owner=a->>'owner' AND number=(a->>'number')::bigint;
 IF kind IN (2,3) AND stored IS NULL THEN RAISE EXCEPTION 'Missing business account type'; END IF;
 IF stored IS NOT NULL AND stored<>kind THEN RAISE EXCEPTION 'Conflicting account type'; END IF;
END;
$$ LANGUAGE plpgsql;
CREATE OR REPLACE FUNCTION dydx_public_event_handler(subtype text, height int, tx int, idx int, data jsonb) RETURNS jsonb AS $$
DECLARE
 eid bytea := dydx_event_id_from_parts(height,tx,idx);
 row_ jsonb := data;
 previous jsonb;
 account_ jsonb;
 target text;
BEGIN
 IF subtype='spot_account' THEN
  account_=data->'account';
  IF account_->>'endpointKind'<>'subaccount' OR (account_->>'accountType')::int NOT IN (2,3) THEN RAISE EXCEPTION 'Invalid business account'; END IF;
  SELECT to_jsonb(s.*) INTO previous FROM spot_accounts s WHERE owner=account_->>'owner' AND number=(account_->>'number')::bigint;
  IF previous IS NOT NULL AND previous->>'accountType'<>account_->>'accountType' THEN RAISE EXCEPTION 'Conflicting account type'; END IF;
 ELSIF subtype='spot_fill' THEN
  PERFORM dydx_require_public_account(data->'makerOrder'->'account');
  PERFORM dydx_require_public_account(data->'takerOrder'->'account');
 ELSIF subtype='spot_transfer' THEN
  PERFORM dydx_require_public_account(data->'sender'); PERFORM dydx_require_public_account(data->'recipient');
 ELSIF subtype IN ('spot_order','spot_operation_skipped') THEN
  PERFORM dydx_require_public_account(data->'order'->'account');
 ELSIF subtype='spot_balance' THEN
  PERFORM dydx_require_public_account(data->'account');
 END IF;
 IF subtype IN ('spot_account','spot_balance') THEN row_=data || (data->'account'); END IF;
 IF subtype IN ('spot_order','spot_operation_skipped') THEN row_=data || (data->'order') || (data->'order'->'account'); END IF;
 IF subtype='spot_order' AND NOT (data->>'snapshotAvailable')::boolean THEN
  SELECT to_jsonb(s.*) INTO previous FROM spot_orders s WHERE owner=row_->>'owner' AND number=(row_->>'number')::bigint AND "clientId"=(row_->>'clientId')::bigint AND "orderFlags"=(row_->>'orderFlags')::bigint AND "clobPairId"=(row_->>'clobPairId')::bigint;
  IF previous IS NULL THEN RAISE EXCEPTION 'Order tombstone has no placement snapshot'; END IF;
  row_=previous || (row_ - ARRAY['side','quantums','subticks','totalFilled','remainingQuantums','goodTilBlockTime','orderEpoch','maxTradingFeePpm']);
 END IF;
 IF subtype='btc_deposit' THEN
  SELECT to_jsonb(s.*) INTO previous FROM btc_deposits s WHERE "genesisHash"=data->>'genesisHash' AND txid=data->>'txid' AND vout=(data->>'vout')::bigint;
  IF coalesce((previous->>'creditPresent')::boolean,false) THEN
   row_=row_ || jsonb_build_object('creditPresent',true,'creditedAmountSat',previous->>'creditedAmountSat');
  END IF;
 END IF;
 row_=row_ || jsonb_build_object('eventId','\x'||encode(eid,'hex'),'lastEventId','\x'||encode(eid,'hex'),'id','current');

 IF row_->>'amountQuantums'='' THEN row_=row_-'amountQuantums'; ELSIF jsonb_exists(row_,'amountQuantums') AND row_->>'amountQuantums' !~ '^(0|[1-9][0-9]*)$' THEN RAISE EXCEPTION 'Invalid public quantity amountQuantums'; END IF;
 IF row_->>'amountSat'='' THEN row_=row_-'amountSat'; ELSIF jsonb_exists(row_,'amountSat') AND row_->>'amountSat' !~ '^(0|[1-9][0-9]*)$' THEN RAISE EXCEPTION 'Invalid public quantity amountSat'; END IF;
 IF row_->>'baseQuantums'='' THEN row_=row_-'baseQuantums'; ELSIF jsonb_exists(row_,'baseQuantums') AND row_->>'baseQuantums' !~ '^(0|[1-9][0-9]*)$' THEN RAISE EXCEPTION 'Invalid public quantity baseQuantums'; END IF;
 IF row_->>'burnDeltaSat'='' THEN row_=row_-'burnDeltaSat'; ELSIF jsonb_exists(row_,'burnDeltaSat') AND row_->>'burnDeltaSat' !~ '^(0|[1-9][0-9]*)$' THEN RAISE EXCEPTION 'Invalid public quantity burnDeltaSat'; END IF;
 IF row_->>'changeSat'='' THEN row_=row_-'changeSat'; ELSIF jsonb_exists(row_,'changeSat') AND row_->>'changeSat' !~ '^(0|[1-9][0-9]*)$' THEN RAISE EXCEPTION 'Invalid public quantity changeSat'; END IF;
 IF row_->>'creditedAmountSat'='' THEN row_=row_-'creditedAmountSat'; ELSIF jsonb_exists(row_,'creditedAmountSat') AND row_->>'creditedAmountSat' !~ '^(0|[1-9][0-9]*)$' THEN RAISE EXCEPTION 'Invalid public quantity creditedAmountSat'; END IF;
 IF row_->>'deficitSat'='' THEN row_=row_-'deficitSat'; ELSIF jsonb_exists(row_,'deficitSat') AND row_->>'deficitSat' !~ '^(0|[1-9][0-9]*)$' THEN RAISE EXCEPTION 'Invalid public quantity deficitSat'; END IF;
 IF row_->>'destinationAmountSat'='' THEN row_=row_-'destinationAmountSat'; ELSIF jsonb_exists(row_,'destinationAmountSat') AND row_->>'destinationAmountSat' !~ '^(0|[1-9][0-9]*)$' THEN RAISE EXCEPTION 'Invalid public quantity destinationAmountSat'; END IF;
 IF row_->>'feeSat'='' THEN row_=row_-'feeSat'; ELSIF jsonb_exists(row_,'feeSat') AND row_->>'feeSat' !~ '^(0|[1-9][0-9]*)$' THEN RAISE EXCEPTION 'Invalid public quantity feeSat'; END IF;
 IF row_->>'lockedSat'='' THEN row_=row_-'lockedSat'; ELSIF jsonb_exists(row_,'lockedSat') AND row_->>'lockedSat' !~ '^(0|[1-9][0-9]*)$' THEN RAISE EXCEPTION 'Invalid public quantity lockedSat'; END IF;
 IF row_->>'makerFeeQuoteQuantums'='' THEN row_=row_-'makerFeeQuoteQuantums'; ELSIF jsonb_exists(row_,'makerFeeQuoteQuantums') AND row_->>'makerFeeQuoteQuantums' !~ '^(0|[1-9][0-9]*)$' THEN RAISE EXCEPTION 'Invalid public quantity makerFeeQuoteQuantums'; END IF;
 IF row_->>'quantums'='' THEN row_=row_-'quantums'; ELSIF jsonb_exists(row_,'quantums') AND row_->>'quantums' !~ '^(0|[1-9][0-9]*)$' THEN RAISE EXCEPTION 'Invalid public quantity quantums'; END IF;
 IF row_->>'quoteQuantums'='' THEN row_=row_-'quoteQuantums'; ELSIF jsonb_exists(row_,'quoteQuantums') AND row_->>'quoteQuantums' !~ '^(0|[1-9][0-9]*)$' THEN RAISE EXCEPTION 'Invalid public quantity quoteQuantums'; END IF;
 IF row_->>'remainingQuantums'='' THEN row_=row_-'remainingQuantums'; ELSIF jsonb_exists(row_,'remainingQuantums') AND row_->>'remainingQuantums' !~ '^(0|[1-9][0-9]*)$' THEN RAISE EXCEPTION 'Invalid public quantity remainingQuantums'; END IF;
 IF row_->>'reserveSat'='' THEN row_=row_-'reserveSat'; ELSIF jsonb_exists(row_,'reserveSat') AND row_->>'reserveSat' !~ '^(0|[1-9][0-9]*)$' THEN RAISE EXCEPTION 'Invalid public quantity reserveSat'; END IF;
 IF row_->>'statefulReservedQuantums'='' THEN row_=row_-'statefulReservedQuantums'; ELSIF jsonb_exists(row_,'statefulReservedQuantums') AND row_->>'statefulReservedQuantums' !~ '^(0|[1-9][0-9]*)$' THEN RAISE EXCEPTION 'Invalid public quantity statefulReservedQuantums'; END IF;
 IF row_->>'stepBaseQuantums'='' THEN row_=row_-'stepBaseQuantums'; ELSIF jsonb_exists(row_,'stepBaseQuantums') AND row_->>'stepBaseQuantums' !~ '^(0|[1-9][0-9]*)$' THEN RAISE EXCEPTION 'Invalid public quantity stepBaseQuantums'; END IF;
 IF row_->>'subticks'='' THEN row_=row_-'subticks'; ELSIF jsonb_exists(row_,'subticks') AND row_->>'subticks' !~ '^(0|[1-9][0-9]*)$' THEN RAISE EXCEPTION 'Invalid public quantity subticks'; END IF;
 IF row_->>'subticksPerTick'='' THEN row_=row_-'subticksPerTick'; ELSIF jsonb_exists(row_,'subticksPerTick') AND row_->>'subticksPerTick' !~ '^(0|[1-9][0-9]*)$' THEN RAISE EXCEPTION 'Invalid public quantity subticksPerTick'; END IF;
 IF row_->>'supplySat'='' THEN row_=row_-'supplySat'; ELSIF jsonb_exists(row_,'supplySat') AND row_->>'supplySat' !~ '^(0|[1-9][0-9]*)$' THEN RAISE EXCEPTION 'Invalid public quantity supplySat'; END IF;
 IF row_->>'takerFeeQuoteQuantums'='' THEN row_=row_-'takerFeeQuoteQuantums'; ELSIF jsonb_exists(row_,'takerFeeQuoteQuantums') AND row_->>'takerFeeQuoteQuantums' !~ '^(0|[1-9][0-9]*)$' THEN RAISE EXCEPTION 'Invalid public quantity takerFeeQuoteQuantums'; END IF;
 IF row_->>'totalFilled'='' THEN row_=row_-'totalFilled'; ELSIF jsonb_exists(row_,'totalFilled') AND row_->>'totalFilled' !~ '^(0|[1-9][0-9]*)$' THEN RAISE EXCEPTION 'Invalid public quantity totalFilled'; END IF;
 IF row_->>'totalFilledMaker'='' THEN row_=row_-'totalFilledMaker'; ELSIF jsonb_exists(row_,'totalFilledMaker') AND row_->>'totalFilledMaker' !~ '^(0|[1-9][0-9]*)$' THEN RAISE EXCEPTION 'Invalid public quantity totalFilledMaker'; END IF;
 IF row_->>'totalFilledTaker'='' THEN row_=row_-'totalFilledTaker'; ELSIF jsonb_exists(row_,'totalFilledTaker') AND row_->>'totalFilledTaker' !~ '^(0|[1-9][0-9]*)$' THEN RAISE EXCEPTION 'Invalid public quantity totalFilledTaker'; END IF;
 IF row_->>'totalQuantums'='' THEN row_=row_-'totalQuantums'; ELSIF jsonb_exists(row_,'totalQuantums') AND row_->>'totalQuantums' !~ '^(0|[1-9][0-9]*)$' THEN RAISE EXCEPTION 'Invalid public quantity totalQuantums'; END IF;
 IF row_->>'unissuedSat'='' THEN row_=row_-'unissuedSat'; ELSIF jsonb_exists(row_,'unissuedSat') AND row_->>'unissuedSat' !~ '^(0|[1-9][0-9]*)$' THEN RAISE EXCEPTION 'Invalid public quantity unissuedSat'; END IF;
 IF subtype='spot_balance' AND (row_->>'statefulReservedQuantums')::numeric > (row_->>'totalQuantums')::numeric THEN RAISE EXCEPTION 'Invalid reserved balance'; END IF;
 IF subtype='spot_account' THEN
  INSERT INTO spot_accounts SELECT (jsonb_populate_record(NULL::spot_accounts,row_)).* ON CONFLICT ("owner","number") DO UPDATE SET "account"=EXCLUDED."account","transition"=EXCLUDED."transition","accountType"=EXCLUDED."accountType","endpointKind"=EXCLUDED."endpointKind","lastEventId"=EXCLUDED."lastEventId";
  RETURN jsonb_build_object('publicProjection',true);
 END IF;
 IF subtype='spot_balance' THEN
  INSERT INTO spot_asset_positions SELECT (jsonb_populate_record(NULL::spot_asset_positions,row_)).* ON CONFLICT ("owner","number","assetId") DO UPDATE SET "account"=EXCLUDED."account","totalQuantums"=EXCLUDED."totalQuantums","statefulReservedQuantums"=EXCLUDED."statefulReservedQuantums","orderEpoch"=EXCLUDED."orderEpoch","lastEventId"=EXCLUDED."lastEventId";
  RETURN jsonb_build_object('publicProjection',true);
 END IF;
 IF subtype='spot_transfer' THEN
  INSERT INTO spot_transfers SELECT (jsonb_populate_record(NULL::spot_transfers,row_)).*;
  RETURN jsonb_build_object('publicProjection',true);
 END IF;
 IF subtype='spot_order' THEN
  INSERT INTO spot_orders SELECT (jsonb_populate_record(NULL::spot_orders,row_)).* ON CONFLICT ("owner","number","clientId","orderFlags","clobPairId") DO UPDATE SET "order"=EXCLUDED."order","side"=EXCLUDED."side","quantums"=EXCLUDED."quantums","subticks"=EXCLUDED."subticks","totalFilled"=EXCLUDED."totalFilled","remainingQuantums"=EXCLUDED."remainingQuantums","transition"=EXCLUDED."transition","reason"=EXCLUDED."reason","goodTilBlockTime"=EXCLUDED."goodTilBlockTime","orderEpoch"=EXCLUDED."orderEpoch","maxTradingFeePpm"=EXCLUDED."maxTradingFeePpm","snapshotAvailable"=EXCLUDED."snapshotAvailable","lastEventId"=EXCLUDED."lastEventId";
  RETURN jsonb_build_object('publicProjection',true);
 END IF;
 IF subtype='spot_fill' THEN
  PERFORM dydx_public_fill_order(data->'makerOrder',(data->>'totalFilledMaker')::numeric,eid);
  PERFORM dydx_public_fill_order(data->'takerOrder',(data->>'totalFilledTaker')::numeric,eid);
  INSERT INTO spot_fills SELECT (jsonb_populate_record(NULL::spot_fills,row_)).*;
  RETURN jsonb_build_object('publicProjection',true);
 END IF;
 IF subtype='spot_operation_skipped' THEN
  INSERT INTO spot_operation_skips SELECT (jsonb_populate_record(NULL::spot_operation_skips,row_)).*;
  RETURN jsonb_build_object('publicProjection',true);
 END IF;
 IF subtype='spot_asset_policy' THEN
  INSERT INTO spot_asset_policies SELECT (jsonb_populate_record(NULL::spot_asset_policies,row_)).* ON CONFLICT ("assetId") DO UPDATE SET "status"=EXCLUDED."status","depositsEnabled"=EXCLUDED."depositsEnabled","withdrawalsEnabled"=EXCLUDED."withdrawalsEnabled","spotTradingEnabled"=EXCLUDED."spotTradingEnabled","perpetualEnabled"=EXCLUDED."perpetualEnabled","policyVersion"=EXCLUDED."policyVersion","lifecycleVersion"=EXCLUDED."lifecycleVersion","lastEventId"=EXCLUDED."lastEventId";
  RETURN jsonb_build_object('publicProjection',true);
 END IF;
 IF subtype='spot_market' THEN
  INSERT INTO spot_markets SELECT (jsonb_populate_record(NULL::spot_markets,row_)).* ON CONFLICT ("clobPairId") DO UPDATE SET "baseAssetId"=EXCLUDED."baseAssetId","quoteAssetId"=EXCLUDED."quoteAssetId","status"=EXCLUDED."status","pauseSource"=EXCLUDED."pauseSource","finalSettlementStarted"=EXCLUDED."finalSettlementStarted","stepBaseQuantums"=EXCLUDED."stepBaseQuantums","subticksPerTick"=EXCLUDED."subticksPerTick","quantumConversionExponent"=EXCLUDED."quantumConversionExponent","delistCompleted"=EXCLUDED."delistCompleted","delistNextOrder"=EXCLUDED."delistNextOrder","lastEventId"=EXCLUDED."lastEventId";
  RETURN jsonb_build_object('publicProjection',true);
 END IF;
 IF subtype='btc_address' THEN
  SELECT to_jsonb(s.*) INTO previous FROM btc_addresses s WHERE network=row_->>'network' AND "genesisHash"=row_->>'genesisHash' AND owner=row_->>'owner';
  IF previous IS NOT NULL AND coalesce(previous->>'address','')<>'' AND previous->>'address'<>row_->>'address' THEN RAISE EXCEPTION 'Permanent deposit address changed'; END IF;
  INSERT INTO btc_addresses SELECT (jsonb_populate_record(NULL::btc_addresses,row_)).* ON CONFLICT ("network","genesisHash","owner") DO UPDATE SET "address"=EXCLUDED."address","rootId"=EXCLUDED."rootId","initialKeyEpoch"=EXCLUDED."initialKeyEpoch","derivationPath"=EXCLUDED."derivationPath","script"=EXCLUDED."script","transition"=EXCLUDED."transition","scanStartHash"=EXCLUDED."scanStartHash","scanStartHeight"=EXCLUDED."scanStartHeight","lastEventId"=EXCLUDED."lastEventId";
  RETURN jsonb_build_object('publicProjection',true);
 END IF;
 IF subtype='btc_deposit' THEN
  INSERT INTO btc_deposits SELECT (jsonb_populate_record(NULL::btc_deposits,row_)).* ON CONFLICT ("genesisHash","txid","vout") DO UPDATE SET "recipient"=EXCLUDED."recipient","amountSat"=EXCLUDED."amountSat","blockHash"=EXCLUDED."blockHash","blockHeight"=EXCLUDED."blockHeight","txIndex"=EXCLUDED."txIndex","transition"=EXCLUDED."transition","reason"=EXCLUDED."reason","active"=EXCLUDED."active","creditPresent"=EXCLUDED."creditPresent","creditedAmountSat"=EXCLUDED."creditedAmountSat","lastEventId"=EXCLUDED."lastEventId";
  INSERT INTO btc_deposit_events SELECT (jsonb_populate_record(NULL::btc_deposit_events,row_)).*;
  RETURN jsonb_build_object('publicProjection',true);
 END IF;
 IF subtype='btc_withdrawal' THEN
  INSERT INTO btc_withdrawals SELECT (jsonb_populate_record(NULL::btc_withdrawals,row_)).* ON CONFLICT ("requestId") DO UPDATE SET "planId"=EXCLUDED."planId","revision"=EXCLUDED."revision","permitId"=EXCLUDED."permitId","attempt"=EXCLUDED."attempt","owner"=EXCLUDED."owner","transition"=EXCLUDED."transition","reason"=EXCLUDED."reason","destinationAmountSat"=EXCLUDED."destinationAmountSat","feeSat"=EXCLUDED."feeSat","changeSat"=EXCLUDED."changeSat","txid"=EXCLUDED."txid","blockHash"=EXCLUDED."blockHash","includedOnly"=EXCLUDED."includedOnly","displaced"=EXCLUDED."displaced","lastEventId"=EXCLUDED."lastEventId";
  INSERT INTO btc_withdrawal_events SELECT (jsonb_populate_record(NULL::btc_withdrawal_events,row_)).*;
  RETURN jsonb_build_object('publicProjection',true);
 END IF;
 IF subtype='btc_bridge_summary' THEN
  INSERT INTO btc_bridge_summaries SELECT (jsonb_populate_record(NULL::btc_bridge_summaries,row_)).*;
  INSERT INTO btc_bridge_summary_current SELECT (jsonb_populate_record(NULL::btc_bridge_summary_current,row_)).* ON CONFLICT ("id") DO UPDATE SET "reserveSat"=EXCLUDED."reserveSat","supplySat"=EXCLUDED."supplySat","unissuedSat"=EXCLUDED."unissuedSat","lockedSat"=EXCLUDED."lockedSat","deficitSat"=EXCLUDED."deficitSat","paused"=EXCLUDED."paused","pauseReason"=EXCLUDED."pauseReason","reconciling"=EXCLUDED."reconciling","lastEventId"=EXCLUDED."lastEventId";
  RETURN jsonb_build_object('publicProjection',true);
 END IF;
 RAISE EXCEPTION 'Unsupported public subtype %',subtype;
END;
$$ LANGUAGE plpgsql;
