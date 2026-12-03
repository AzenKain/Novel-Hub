import { api } from "@/config/api";
import type {
  BookRequest,
  CommonResponse,
  CreateBookRequestPayload,
  ListBookRequestsParams,
  PaginatedResponse,
  ReviewBookRequestPayload,
} from "@/types";
import axios from "axios";

export const bookRequestService = {
  async list(
    params?: ListBookRequestsParams,
  ): Promise<PaginatedResponse<BookRequest>> {
    try {
      const search = new URLSearchParams();
      if (params?.scope) search.set("scope", params.scope);
      if (params?.status) search.set("status", params.status);
      if (params?.q?.trim()) search.set("q", params.q.trim());
      if (params?.limit) search.set("limit", String(params.limit));
      if (params?.offset !== undefined)
        search.set("offset", String(params.offset));
      const qs = search.toString();
      const res = await api.get(`/book-requests${qs ? `?${qs}` : ""}`);
      return res.data;
    } catch (error) {
      if (axios.isAxiosError(error) && error.response) {
        return error.response.data as PaginatedResponse<BookRequest>;
      }
      throw error;
    }
  },

  async create(
    payload: CreateBookRequestPayload,
  ): Promise<CommonResponse<BookRequest>> {
    try {
      const res = await api.post("/book-requests", payload);
      return res.data;
    } catch (error) {
      if (axios.isAxiosError(error) && error.response) {
        return error.response.data as CommonResponse<BookRequest>;
      }
      throw error;
    }
  },

  async review(
    id: string,
    payload: ReviewBookRequestPayload,
  ): Promise<CommonResponse<BookRequest>> {
    try {
      const res = await api.patch(
        `/book-requests/${encodeURIComponent(id)}`,
        payload,
      );
      return res.data;
    } catch (error) {
      if (axios.isAxiosError(error) && error.response) {
        return error.response.data as CommonResponse<BookRequest>;
      }
      throw error;
    }
  },

  async remove(id: string): Promise<CommonResponse<null>> {
    try {
      const res = await api.delete(`/book-requests/${encodeURIComponent(id)}`);
      return res.data;
    } catch (error) {
      if (axios.isAxiosError(error) && error.response) {
        return error.response.data as CommonResponse<null>;
      }
      throw error;
    }
  },
};
