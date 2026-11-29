import { api } from "@/config/api";
import type { CommonResponse, KosyncSetup } from "@/types";
import axios from "axios";

function toCommonResponse<T>(error: unknown): CommonResponse<T> {
  if (axios.isAxiosError(error) && error.response) {
    return error.response.data as CommonResponse<T>;
  }
  throw error;
}

export const kosyncService = {
  async getSetup(): Promise<CommonResponse<KosyncSetup>> {
    try {
      const res = await api.get("/sync/koreader-setup");
      return res.data;
    } catch (error) {
      return toCommonResponse<KosyncSetup>(error);
    }
  },

  async regenerate(): Promise<CommonResponse<KosyncSetup>> {
    try {
      const res = await api.post("/sync/koreader-setup/regenerate");
      return res.data;
    } catch (error) {
      return toCommonResponse<KosyncSetup>(error);
    }
  },

  async revoke(): Promise<CommonResponse<void>> {
    try {
      const res = await api.delete("/sync/koreader-setup");
      return res.data;
    } catch (error) {
      return toCommonResponse<void>(error);
    }
  },
};
