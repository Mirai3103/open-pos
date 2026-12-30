import axios, { type AxiosRequestConfig, type AxiosResponse } from "axios";
import { ApiError } from "./unwrap";
import { useSessionStore } from "@/stores/use-session-store";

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

export interface TransportFailure {
  error: ApiError;
  url?: string;
}

type TransportFailureHandler = (failure: TransportFailure) => Promise<void> | void;

let transportFailureHandler: TransportFailureHandler | undefined;

function configUrl(error: unknown): string | undefined {
  if (typeof error !== "object" || error === null || !("config" in error)) return undefined;
  const { config } = error;
  if (typeof config !== "object" || config === null || !("url" in config)) return undefined;
  return typeof config.url === "string" ? config.url : undefined;
}

/** Installs the recovery seam; returns a restore function for tests. */
export function setTransportFailureHandler(handler: TransportFailureHandler | undefined): () => void {
  const previous = transportFailureHandler;
  transportFailureHandler = handler;
  return () => {
    transportFailureHandler = previous;
  };
}

axiosInstance.interceptors.response.use(
  (response) => response,
  async (error) => {
    // A request the client aborted says nothing about the server.
    if (axios.isCancel(error)) return Promise.reject(error);
    const apiError = await toApiErrorAsync(error);
    if (transportFailureHandler) {
      try {
        await transportFailureHandler({ error: apiError, url: configUrl(error) });
      } catch {
        // Recovery must never mask the request's own failure.
      }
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
