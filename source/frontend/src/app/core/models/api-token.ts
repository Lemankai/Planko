export type TokenScope = 'global' | 'project';

export interface ApiToken {
  id: string;
  name: string;
  token_prefix: string;
  scope: TokenScope;
  project_id: string | null;
  is_active: boolean;
  expires_at: string | null;
  last_used_at: string | null;
  created_at: string;
  created_by: string;
}

export interface CreateApiTokenRequest {
  name: string;
  scope: TokenScope;
  project_id?: string | null;
  expires_at?: string | null;
}

/** Response shape for Create and Regenerate — includes the one-time plaintext. */
export interface ApiTokenWithSecret extends ApiToken {
  token: string;
}
