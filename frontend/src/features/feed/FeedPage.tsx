import { useQuery } from "@tanstack/react-query";
import { useSearchParams } from "react-router";
import { useDocumentTitle } from "../../shared";
import { listingsQueryOptions } from "../listings";
import { listingKindLabel, type FeedKindFilter } from "../listings/types";
import { buildFeedSearchParams, parseKindParam } from "./feedFilters";
import { Hero } from "./Hero";
import { LatestPostsSection } from "./LatestPostsSection";

const EMPTY: never[] = [];

export function FeedPage() {
  const [searchParams, setSearchParams] = useSearchParams();

  const kind = parseKindParam(searchParams.get("kind"));
  const query = searchParams.get("q") ?? "";

  useDocumentTitle(kind ? listingKindLabel[kind] : undefined);

  const listingsQuery = useQuery(listingsQueryOptions());

  function handleKindChange(nextKind: FeedKindFilter) {
    setSearchParams((prev) => buildFeedSearchParams(prev, { kind: nextKind }));
  }

  function handleQueryChange(nextQuery: string) {
    setSearchParams((prev) => buildFeedSearchParams(prev, { q: nextQuery }), {
      replace: true,
    });
  }

  function handleSuggestionSelect(nextQuery: string) {
    setSearchParams((prev) =>
      buildFeedSearchParams(prev, { kind: "", q: nextQuery }),
    );
  }

  function handleResetFilters() {
    setSearchParams((prev) => buildFeedSearchParams(prev, { kind: "", q: "" }));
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
