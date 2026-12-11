import { queryOptions, type QueryClient } from "@tanstack/react-query";
import { throwIfNotOk } from "../../lib/httpError";
import type {
  ForSaleItem,
  ListingsResponse,
  ServiceItem,
  WorkItem,
} from "./types";

export const LIST_STALE_TIME = 5 * 60 * 1000;

async function fetchJson<T>(path: string, signal: AbortSignal): Promise<T> {
  const res = await fetch(`/api${path}`, { signal });
  throwIfNotOk(res);
  return (await res.json()) as T;
}

export const listingsQueryOptions = () =>
  queryOptions({
    queryKey: ["listings"] as const,
    staleTime: LIST_STALE_TIME,
    queryFn: ({ signal }) => fetchJson<ListingsResponse>("/listings", signal),
  });

export const workDetailQueryOptions = (
  queryClient: QueryClient,
  id: string | undefined,
) =>
  queryOptions({
    queryKey: ["work", id] as const,
    enabled: Boolean(id),
    staleTime: LIST_STALE_TIME,
    queryFn: ({ signal }) => fetchJson<WorkItem>(`/work/${id}`, signal),
    initialData: () =>
      queryClient
        .getQueryData(listingsQueryOptions().queryKey)
        ?.work.find((w) => w.id === id),
    initialDataUpdatedAt: () =>
      queryClient.getQueryState(listingsQueryOptions().queryKey)?.dataUpdatedAt,
  });

export const forSaleDetailQueryOptions = (
  queryClient: QueryClient,
  id: string | undefined,
) =>
  queryOptions({
    queryKey: ["for-sale", id] as const,
    enabled: Boolean(id),
    staleTime: LIST_STALE_TIME,
    queryFn: ({ signal }) => fetchJson<ForSaleItem>(`/for-sale/${id}`, signal),
    initialData: () =>
      queryClient
        .getQueryData(listingsQueryOptions().queryKey)
        ?.forSale.find((m) => m.id === id),
    initialDataUpdatedAt: () =>
      queryClient.getQueryState(listingsQueryOptions().queryKey)?.dataUpdatedAt,
  });

export const serviceDetailQueryOptions = (
  queryClient: QueryClient,
  id: string | undefined,
) =>
  queryOptions({
    queryKey: ["services", id] as const,
    enabled: Boolean(id),
    staleTime: LIST_STALE_TIME,
    queryFn: ({ signal }) => fetchJson<ServiceItem>(`/services/${id}`, signal),
    initialData: () =>
      queryClient
        .getQueryData(listingsQueryOptions().queryKey)
        ?.services.find((s) => s.id === id),
    initialDataUpdatedAt: () =>
      queryClient.getQueryState(listingsQueryOptions().queryKey)?.dataUpdatedAt,
  });