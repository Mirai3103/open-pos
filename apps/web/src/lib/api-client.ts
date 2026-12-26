import axios, { type AxiosRequestConfig, type AxiosResponse } from "axios";
import { ApiError } from "./unwrap";
import { useSessionStore } from "@/stores/use-session-store";
import { shouldReportNetworkDisruption, useConnectionStore } from "@/stores/use-connection-store";

export const axiosInstance = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL || "/api/v1",
  timeout: 15000,
  headers: {
    "Content-Type": "application/json",
  },
});

axiosInstance.interceptors.request.use((config) => {
  const token = useSessionStore.getState().token;
  if (token && config.headers) {
    config.headers.Authorization = `Bearer ${token}`;
  }
  return config;
});

interface AxiosLikeError {
  response?: { status?: number; data?: { error?: { code?: string; message?: string } } };
  message?: string;
}

/** Normalizes anything axios rejects with into an ApiError. */
export function toApiError(error: unknown): ApiError {
  if (error instanceof ApiError) return error;
  const e = error as AxiosLikeError;
  const status = e.response?.status ?? 0;
  if (status === 0) {
    return new ApiError(0, "NETWORK_ERROR", e.message ?? "Network Error");
  }
  return new ApiError(
    status,
    e.response?.data?.error?.code ?? "UNKNOWN",
    e.response?.data?.error?.message ?? e.message ?? "Đã xảy ra lỗi",
  );
}

/**
 * Async variant of {@link toApiError} that also parses JSON error envelopes
 * returned inside a Blob (e.g. failed `responseType: "blob"` .xlsx downloads).
 */
export async function toApiErrorAsync(error: unknown): Promise<ApiError> {
  if (error instanceof ApiError) return error;
  const e = error as { response?: { status?: number; data?: unknown }; message?: string };
  const status = e.response?.status ?? 0;
  if (status === 0) {
    return new ApiError(0, "NETWORK_ERROR", e.message ?? "Network Error");
  }
  if (typeof Blob !== "undefined" && e.response?.data instanceof Blob) {
    try {
      const text = await e.response.data.text();
      const parsed = JSON.parse(text) as { error?: { code?: string; message?: string } };
      if (parsed?.error) {
        return new ApiError(
          status,
          parsed.error.code ?? "UNKNOWN",
          parsed.error.message ?? e.message ?? "Đã xảy ra lỗi",
        );
      }
    } catch {
      // Fall through to standard toApiError when blob is not valid JSON.
    }
  }
  return toApiError(error);
}

axiosInstance.interceptors.response.use(
  (response) => response,
  async (error) => {
    // A request the client aborted says nothing about the server.
    if (axios.isCancel(error)) return Promise.reject(error);
    const apiError = await toApiErrorAsync(error);
    // 401 means the Staff Access Session is gone. 403 is ambiguous between a
    // locked session and an authority denial, and is resolved in query-client.
    if (apiError.status === 401) {
      useSessionStore.getState().clear();
    }
    if (shouldReportNetworkDisruption(apiError.status)) {
      void useConnectionStore.getState().probeHealth();
    }
    return Promise.reject(apiError);
  },
);

export const customAxiosInstance = <T>(
  config: AxiosRequestConfig,
  options?: AxiosRequestConfig,
): Promise<T> => {
  return axiosInstance({
    ...config,
    ...options,
  }).then((response: AxiosResponse<T>) => response.data);
};
