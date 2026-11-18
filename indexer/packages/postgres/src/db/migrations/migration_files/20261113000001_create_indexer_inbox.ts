import * as Knex from 'knex';

export async function up(knex: Knex): Promise<void> {
  await knex.schema.createTable('indexer_sync_state', (t) => {
    t.integer('id').primary();
    t.string('chainId').notNullable().unique();
    t.bigInteger('projectedHeight').notNullable().defaultTo(-1);
    t.bigInteger('knownHeight').notNullable().defaultTo(-1);
    t.bigInteger('pendingBytes').notNullable().defaultTo(0);
    t.integer('pendingCount').notNullable().defaultTo(0);
    t.string('reason').notNullable().defaultTo('awaiting_blocks');
    t.timestamp('observedAt').notNullable().defaultTo(knex.fn.now());
  });
  await knex.schema.createTable('indexer_block_inbox', (t) => {
    t.string('chainId').notNullable();
    t.bigInteger('height').notNullable();
    t.string('blockHash').notNullable();
    t.string('digest').notNullable();
    t.binary('payload').nullable();
    t.integer('byteLength').notNullable();
    t.boolean('projected').notNullable().defaultTo(false);
    t.string('sourceOffset').notNullable();
    t.string('sourceTopic').nullable();
    t.integer('sourcePartition').nullable();
    t.timestamp('receivedAt').notNullable().defaultTo(knex.fn.now());
    t.primary(['chainId', 'height']);
    t.index(['chainId', 'projected', 'height']);
  });
}
export async function down(knex: Knex): Promise<void> {
  await knex.schema.dropTableIfExists('indexer_block_inbox');
  await knex.schema.dropTableIfExists('indexer_sync_state');
}
