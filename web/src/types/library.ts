import type { ReactNode } from "react";

import type { MetadataCount } from "./book";

export interface Library {
  id: string;
  name: string;
  created_at: string;
  updated_at: string;
}

export interface LibraryStats {
  total_books: number;
  need_review: number;
  series_tracked: number;
}

export type VisibilityMode = "private" | "shared" | "public";
export type ClubMemberRole = "owner" | "editor" | "member" | "viewer";

export interface ClubMember {
  id: string;
  user_id: string;
  email: string;
  full_name: string;
  avatar_url?: string;
  role: ClubMemberRole;
  created_at: string;
  updated_at: string;
}

export interface UpsertClubMemberPayload {
  email?: string;
  user_id?: string;
  role: Exclude<ClubMemberRole, "owner">;
}

export interface Collection {
  id: string;
  user_id: string;
  owner_name?: string;
  name: string;
  description?: string;
  visibility?: VisibilityMode;
  share_highlights?: boolean;
  book_count?: number;
  member_count?: number;
  access_role?: ClubMemberRole;
  created_at: string;
  updated_at: string;
}

export interface ReadingGoal {
  user_id: string;
  target_words_per_day: number;
  target_books_per_year: number;
  updated_at: string;
}

export interface SmartCollectionRule {
  search?: string;
  library_id?: string;
  nav?: string;
  collection?: string;
  chip?: string;
  facet?: string;
  facet_id?: string;
}

export interface SmartCollection {
  id: string;
  user_id: string;
  name: string;
  rule: SmartCollectionRule;
  created_at: string;
  updated_at: string;
}

export type LibraryNavItem = {
  id: string;
  label: string;
  icon: ReactNode;
};

export type MetadataFacetSection = {
  nav: string;
  type: string;
  label: string;
  icon: ReactNode;
  items: MetadataCount[];
};
