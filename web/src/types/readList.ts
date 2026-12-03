import type { Book } from "./book";
import type { ClubMemberRole, VisibilityMode } from "./library";

export interface ReadList {
  id: string;
  user_id: string;
  owner_name?: string;
  name: string;
  description: string;
  visibility?: VisibilityMode;
  share_highlights?: boolean;
  book_count: number;
  member_count?: number;
  access_role?: ClubMemberRole;
  created_at: string;
  updated_at: string;
}

export interface ReadListBook {
  position: number;
  book: Book;
}

export interface ReadListNext {
  position: number;
  book?: Book;
  has_next: boolean;
}

export interface CBLUnmatchedEntry {
  series: string;
  number: string;
  reason: string;
}

export interface ImportCBLResult {
  read_list: ReadList;
  total: number;
  matched: number;
  unmatched: CBLUnmatchedEntry[];
}
