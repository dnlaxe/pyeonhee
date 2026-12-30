import { useParams, useSearchParams } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { AppError } from "../../lib/httpError";
import { listingsQueryOptions } from "../listings/queries";
import { listingKindLabel, type ListingKind } from "../listings/types";
import {
  Button,
  Container,
  ErrorMessage,
  formatTimeSince,
  Skeleton,
  usePageMeta,
} from "../../shared";
import {
  fetchManageListing,
  invalidLinkError,
  isListingKind,
  takedownListing,
  type ManageListing,
} from "./api";

const detailPathPrefix: Record<ListingKind, string> = {
  work: "/work",
  "for-sale": "/for-sale",
  service: "/services",
};

const detailQueryPrefix: Record<ListingKind, string> = {
  work: "work",
  "for-sale": "for-sale",
  service: "services",
};

export function ManageListingPage() {
  const { kind, id } = useParams<{ kind?: string; id?: string }>();
  const [searchParams] = useSearchParams();
  const token = searchParams.get("token")?.trim() ?? "";
  const queryClient = useQueryClient();

  const validKind = isListingKind(kind) ? kind : null;
  const validId = id?.trim() ?? "";
  const hasValidParams = validKind !== null && validId !== "" && token !== "";

  const manageQueryKey = ["manage-listing", validKind, validId, token] as const;

  const { data, isPending, error, refetch } = useQuery({
    queryKey: manageQueryKey,
    enabled: hasValidParams,
    staleTime: 0,
    retry: (failureCount, err) =>
      !(err instanceof AppError && err.status === 404) && failureCount < 1,
    queryFn: ({ signal }) => {
      if (!validKind) throw invalidLinkError();
      return fetchManageListing(validKind, validId, token, signal);
    },
  });

  const takedown = useMutation({
    mutationFn: () => {
      if (!validKind) throw invalidLinkError();
      return takedownListing(validKind, validId, token);
    },
    onSuccess: () => {
      queryClient.setQueryData<ManageListing>(manageQueryKey, (prev) =>
        prev ? { ...prev, status: "removed" } : prev,
      );
      void queryClient.invalidateQueries({
        queryKey: listingsQueryOptions().queryKey,
      });
      if (validKind) {
        queryClient.removeQueries({
          queryKey: [detailQueryPrefix[validKind], validId],
        });
      }
    },
  });

  const pageTitle = !hasValidParams
    ? "Link not valid"
    : data?.status === "removed"
      ? "Post taken down"
      : data?.status === "expired"
        ? "Post expired"
        : data
          ? `Manage ${data.title}`
          : "Manage post";

  usePageMeta({ title: pageTitle, noIndex: true });

  if (!hasValidParams) {
    return (
      <main>
        <ErrorMessage error={invalidLinkError()} variant="page" />
      </main>
    );
  }

  if (isPending) {
    return (
      <main>
        <article
          className="py-8 pb-20 md:py-10"
          aria-busy="true"
          aria-label="Loading post details"
        >
          <Container narrow>
            <Skeleton extraClass="mb-4 h-8 w-2/3" />
            <div className="mb-6 flex flex-col gap-2">
              <Skeleton extraClass="h-4 w-full" />
              <Skeleton extraClass="h-4 w-4/5" />
            </div>
            <Skeleton media extraClass="h-28 w-full" />
          </Container>
        </article>
      </main>
    );
  }

  if (error) {
    return (
      <main>
        <ErrorMessage
          error={error}
          variant="page"
          onRetry={() => {
            void refetch();
          }}
        />
      </main>
    );
  }

  if (!data) {
    return (
      <main>
        <ErrorMessage error={invalidLinkError()} variant="page" />
      </main>
    );
  }

  if (data.status === "removed") {
    return (
      <main>
        <article className="py-8 pb-20 md:py-10">
          <Container narrow extraClass="flex flex-col items-start gap-4">
            <div role={takedown.isSuccess ? "status" : undefined}>
              <h1 className="heading-page m-0">Post taken down</h1>
              <p className="text-intro m-0 mt-3">
                {takedown.isSuccess
                  ? `"${data.title}" has been removed from pyeonhee and is no longer visible.`
                  : `"${data.title}" has already been taken down and is no longer visible on pyeonhee.`}
              </p>
            </div>
            <Button to="/" variant="secondary">
              Back to latest posts
            </Button>
          </Container>
        </article>
      </main>
    );
  }

  if (data.status === "expired") {
    return (
      <main>
        <article className="py-8 pb-20 md:py-10">
          <Container narrow extraClass="flex flex-col items-start gap-4">
            <h1 className="heading-page m-0">This post has expired</h1>
            <p className="text-intro m-0">
              &ldquo;{data.title}&rdquo; has expired and is no longer visible on
              pyeonhee.
            </p>
            <Button to="/" variant="secondary">
              Back to latest posts
            </Button>
          </Container>
        </article>
      </main>
    );
  }

  const liveHref = `${detailPathPrefix[data.kind]}/${data.id}`;

  return (
    <main>
      <article className="py-8 pb-20 md:py-10">
        <Container narrow extraClass="flex flex-col gap-5">
          <div>
            <h1 className="heading-page m-0">Take down your post</h1>
            <p className="text-intro m-0 mt-2">
              Remove this listing from pyeonhee right away. This action is
              permanent and cannot be undone.
            </p>
          </div>

          <section className="card-bordered p-5">
            <p className="text-meta m-0 mb-1">
              {listingKindLabel[data.kind]}
              {data.createdAt
                ? ` · Posted ${formatTimeSince(data.createdAt)} ago`
                : ""}
            </p>
            <h2 className="heading-card m-0">{data.title}</h2>
            {data.pinned ? (
              <p className="text-body-sm m-0 mt-3">
                This post is currently pinned. Taking it down removes it
                permanently and cannot be reversed.
              </p>
            ) : null}
          </section>

          {takedown.error ? (
            <ErrorMessage error={takedown.error} variant="inline" />
          ) : null}

          <div className="flex flex-wrap gap-3">
            <Button
              onClick={() => {
                takedown.mutate();
              }}
              disabled={takedown.isPending}
            >
              {takedown.isPending ? "Taking down..." : "Take down post"}
            </Button>
            <Button to={liveHref} variant="secondary">
              View live post
            </Button>
          </div>
        </Container>
      </article>
    </main>
  );
}
