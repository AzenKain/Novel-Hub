export interface ReadAlongLink {
  id: string;
  user_id: string;
  ebook_id: string;
  ebook_file_id?: string;
  audiobook_id: string;
  audio_file_id?: string;
  ebook_title: string;
  ebook_library_id: string;
  ebook_cover_url?: string;
  audiobook_title: string;
  audiobook_library_id: string;
  audiobook_cover_url?: string;
  created_at: string;
  updated_at: string;
}

export interface UpsertReadAlongPayload {
  partner_book_id: string;
  partner_role?: "audiobook" | "ebook";
  ebook_file_id?: string;
  audio_file_id?: string;
}

export interface MediaOverlaySegment {
  id?: string;
  fragment_id: string;
  audio_path: string;
  audio_url: string;
  clip_begin_sec: number;
  clip_end_sec: number;
}

export interface MediaOverlayResponse {
  smil_path?: string;
  audio_url?: string;
  segments: MediaOverlaySegment[];
  has_smil: boolean;
}
