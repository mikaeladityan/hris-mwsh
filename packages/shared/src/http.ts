export interface ApiSuccessResponse<T = unknown> {
  status: true;
  data: T;
}

export interface Errors {
  path: string | undefined;
  message: string;
}
