export type BookRequestStatus =
  | "pending"
  | "approved"
  | "fulfilled"
  | "rejected";

export interface BookRequest {
  id: string;
  user_id: string;
  user_name?: string;
  user_email?: string;
  title: string;
  author?: string;
  isbn?: string;
  series?: string;
  language?: string;
  cover_url?: string;
  description?: string;
  source?: string;
  external_id?: string;
  note?: string;
  status: BookRequestStatus;
  admin_note?: string;
  fulfilled_book_id?: string;
  fulfilled_book_title?: string;
  reviewed_by?: string;
  reviewed_at?: string;
  created_at: string;
  updated_at: string;
}

export interface CreateBookRequestPayload {
  title: string;
  author?: string;
  isbn?: string;
  series?: string;
  language?: string;
  cover_url?: string;
  description?: string;
  source?: string;
  external_id?: string;
  note?: string;
}

export interface ReviewBookRequestPayload {
  status: BookRequestStatus;
  admin_note?: string;
  fulfilled_book_id?: string;
}

export interface ListBookRequestsParams {
  scope?: "mine" | "all";
  status?: BookRequestStatus | "";
  q?: string;
  limit?: number;
  offset?: number;
}
