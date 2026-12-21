// An ON DELETE RESTRICT block reports 23001 (restrict_violation) from PostgreSQL 18 and 23503 (foreign_key_violation) on 16.
// Migration tests accept both SQLSTATEs; the catalog check in each test proves the RESTRICT action itself.
export const RESTRICT_SQLSTATES: readonly (string | null)[] = ["23001", "23503"];
