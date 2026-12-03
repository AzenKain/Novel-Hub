import { api } from "@/config/api";
import type {
  CommonResponse,
  ReadAlongLink,
  UpsertReadAlongPayload,
} from "@/types";
import axios from "axios";

export const readAlongService = {
  async listForBook(bookId: string): Promise<CommonResponse<ReadAlongLink[]>> {
    try {
      const res = await api.get(
        `/books/${encodeURIComponent(bookId)}/read-along`,
      );
      return res.data;
    } catch (error) {
      if (axios.isAxiosError(error) && error.response) {
        return error.response.data as CommonResponse<ReadAlongLink[]>;
      }
      throw error;
    }
  },

  async link(
    bookId: string,
    payload: UpsertReadAlongPayload,
  ): Promise<CommonResponse<ReadAlongLink>> {
    try {
      const res = await api.post(
        `/books/${encodeURIComponent(bookId)}/read-along`,
        payload,
      );
      return res.data;
    } catch (error) {
      if (axios.isAxiosError(error) && error.response) {
        return error.response.data as CommonResponse<ReadAlongLink>;
      }
      throw error;
    }
  },

  async unlink(bookId: string, linkId: string): Promise<CommonResponse<null>> {
    try {
      const res = await api.delete(
        `/books/${encodeURIComponent(bookId)}/read-along/${encodeURIComponent(linkId)}`,
      );
      return res.data;
    } catch (error) {
      if (axios.isAxiosError(error) && error.response) {
        return error.response.data as CommonResponse<null>;
      }
      throw error;
    }
  },
};
