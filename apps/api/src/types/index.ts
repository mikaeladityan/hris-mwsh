export type RequestUser = {
    id: string;
    role: string;
    perms: string[];
    email: string;
    is_system: boolean;
    fid?: string;
    // Issue time (ISO 8601) of the access token that authenticated the request. Act-as issuance reuses it (L168).
    iat?: string;
    // Set only in an act-as session: the real actor. The other fields then name the target.
    act?: { id: string; email: string; sid: string };
};

export type ApiResponse<T> =
    | { success: true; data: T }
    | { success: false; message: string; code: string };

export type { PaginatedResponse } from "@hris/shared";

export type IntegrationClientContext = {
    id: string;
    code: string;
    scopes: string[];
    keyId: string;
};
