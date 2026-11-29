export interface KosyncSetup {
  server_url: string;
  username: string;
  sync_key: string;
  is_local_address: boolean;
  configured: boolean;
  created_at?: string;
  last_used_at?: string | null;
}
