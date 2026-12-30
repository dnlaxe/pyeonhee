import { useQuery } from "@tanstack/react-query";
import { Navigate, useNavigate, useSearchParams } from "react-router";
import { usePageMeta } from "../../shared";
import { listingsQueryOptions } from "../listings";
import { listingKindLabel, type FeedKindFilter } from "../listings/types";
import { buildFeedUrl, feedPathForKind, parseKindParam } from "./feedFilters";
import { Hero } from "./Hero";
import { LatestPostsSection } from "./LatestPostsSection";

const EMPTY: never[] = [];

const feedDescriptionByKind: Record<Exclude<FeedKindFilter, "">, string> = {
  work: "English-friendly jobs and teaching roles in Korea on Pyeonhee.",
  "for-sale":
    "Secondhand items and furniture for sale from foreigners in Korea on Pyeonhee.",
  service:
    "English-friendly clinics, legal, housing, and local services in Korea on Pyeonhee.",
};

type FeedPageProps = {
  routeKind?: Exclude<FeedKindFilter, "">;
};

export function FeedPage({ routeKind }: FeedPageProps = {}) {
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();

  const legacyKind = routeKind ? "" : parseKindParam(searchParams.get("kind"));
  const kind: FeedKindFilter = routeKind ?? legacyKind;
  const query = searchParams.get("q") ?? "";

  usePageMeta({
    title: kind ? listingKindLabel[kind] : undefined,
    description: kind ? feedDescriptionByKind[kind] : undefined,
    canonicalPath: feedPathForKind(kind),
  });

  const listingsQuery = useQuery(listingsQueryOptions());

  if (legacyKind) {
    return <Navigate to={buildFeedUrl(legacyKind, query)} replace />;
  }

  function handleKindChange(nextKind: FeedKindFilter) {
    void navigate(buildFeedUrl(nextKind, query), {
      state: { preserveScroll: true },
    });
  }

  function handleQueryChange(nextQuery: string) {
    setSearchParams(
      (prev) => {
        const next = new URLSearchParams(prev);
        if (nextQuery.length > 0) {
          next.set("q", nextQuery);
        } else {
          next.delete("q");
        }
        return next;
      },
      { replace: true },
    );
  }

  function handleSuggestionSelect(nextQuery: string) {
    void navigate(buildFeedUrl("", nextQuery), {
      state: { preserveScroll: true },
    });
  }

  function handleResetFilters() {
    void navigate("/", { state: { preserveScroll: true } });
  }

  return (
    <main>
      <Hero />
      <LatestPostsSection
        work={listingsQuery.data?.work ?? EMPTY}
        forSale={listingsQuery.data?.forSale ?? EMPTY}
        services={listingsQuery.data?.services ?? EMPTY}
        isPending={listingsQuery.isPending}
        error={listingsQuery.error}
        onRetry={() => {
          void listingsQuery.refetch();
        }}
        kind={kind}
        query={query}
        onKindChange={handleKindChange}
        onQueryChange={handleQueryChange}
        onSuggestionSelect={handleSuggestionSelect}
        onResetFilters={handleResetFilters}
      />
    </main>
  );
}
