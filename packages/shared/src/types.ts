export type PaginatedResponse<T, Q extends object = object> = {
    items:  T[];
    total:  number;
    page:   number;
    take:   number;
    query:  Q;
};
