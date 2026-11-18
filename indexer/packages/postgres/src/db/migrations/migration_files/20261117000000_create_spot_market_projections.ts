import * as Knex from 'knex';
export async function up(k:Knex):Promise<void>{
 await k.schema.createTable('spot_public_trades',t=>{
  t.binary('eventId').primary();t.bigInteger('clobPairId').notNullable();t.bigInteger('blockHeight').notNullable();t.timestamp('blockTime',{useTz:true}).notNullable();
  t.decimal('baseQuantums',78,0).notNullable();t.decimal('quoteQuantums',78,0).notNullable();t.decimal('makerFeeQuoteQuantums',78,0).notNullable();t.decimal('takerFeeQuoteQuantums',78,0).notNullable();t.jsonb('payload').notNullable();
  t.index(['clobPairId','eventId']);t.index(['clobPairId','blockTime','eventId']);
 });
 await k.schema.createTable('spot_candles',t=>{
  t.bigInteger('clobPairId').notNullable();t.text('resolution').notNullable();t.timestamp('startedAt',{useTz:true}).notNullable();t.jsonb('body').notNullable();t.bigInteger('revision').notNullable().defaultTo(1);t.primary(['clobPairId','resolution','startedAt']);
 });
 await k.schema.createTable('spot_market_projection_state',t=>{
  t.integer('id').primary();t.text('chainId').notNullable();t.text('version').notNullable().defaultTo('1');t.bigInteger('projectedHeight').notNullable();t.boolean('backfillComplete').notNullable().defaultTo(false);t.binary('backfillCursor');t.bigInteger('backfillHeight');t.text('status').notNullable().defaultTo('rebuilding');t.jsonb('retention').notNullable().defaultTo('{}');
 });
 await k.schema.createTable('spot_market_changes',t=>{
  t.bigIncrements('changeId').primary();t.bigInteger('clobPairId').notNullable();t.text('kind').notNullable();t.jsonb('object').notNullable();t.bigInteger('blockHeight').notNullable();t.timestamp('createdAt',{useTz:true}).notNullable().defaultTo(k.fn.now());t.index(['clobPairId','changeId']);
 });
}
export async function down(k:Knex):Promise<void>{
 for(const name of ['spot_market_changes','spot_market_projection_state','spot_candles','spot_public_trades'])await k.schema.dropTableIfExists(name);
}
