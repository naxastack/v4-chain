import config from '../config';
import { knexPrimary, knexReadReplica } from '../helpers/knex';
// Production shutdown must never invoke dbHelpers.teardown(), which drops test SQL functions.
export async function close(): Promise<void> {
    await knexPrimary.destroy();
    if (config.IS_USING_DB_READONLY)
        await knexReadReplica.getConnection().destroy();
}
