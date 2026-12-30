import { Link, Navigate, useParams } from "react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Container,
  Prose,
  TagList,
  ErrorMessage,
  formatTimeSince,
  PinIcon,
  usePageMeta,
} from "../../shared";
import { ContactForm } from "./ContactForm";
import { forSaleDetailQueryOptions } from "./queries";
import { DetailSkeleton } from "./DetailSkeleton";
import { MediaGallery } from "./MediaGallery";
import { withLocationTag } from "./tags";
import styles from "./ForSaleDetail.module.css";
import { SimilarPosts } from "../feed";

export function ForSaleDetail() {
  const { id } = useParams<{ id: string }>();
  const queryClient = useQueryClient();

  const {
    data: item,
    isPending,
    error,
    refetch,
  } = useQuery(forSaleDetailQueryOptions(queryClient, id));

  usePageMeta({
    title: item?.title,
    description: item
      ? [item.price, item.location, item.description]
          .filter(Boolean)
          .join(" — ")
      : undefined,
    canonicalPath: id ? `/for-sale/${id}` : undefined,
    noIndex: Boolean(error),
  });

  if (isPending) {
    return <DetailSkeleton kind="for-sale" />;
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

  if (!item) {
    return <Navigate to="/for-sale" replace />;
  }

  const paragraphs = item.description.split("\n").filter(Boolean);

  return (
    <main>
      <article className="pt-5 pb-20 md:pt-7">
        <Container narrow>
          <MediaGallery key={`gallery-${item.id}`} images={item.images} />
          <h1 className={styles.title}>
            {item.pinned ? (
              <span className="pin-detail" aria-label="Pinned">
                <PinIcon />
              </span>
            ) : null}
            {item.title}
          </h1>
          <p className="text-meta m-0 mb-2">
            {formatTimeSince(item.createdAt)}
          </p>
          {item.price ? <p className={styles.price}>{item.price}</p> : null}
          <TagList
            tags={withLocationTag(item.location, item.tags)}
            extraClass="mb-7"
          />
          <Prose paragraphs={paragraphs} />
          <ContactForm
            key={`contact-${item.id}`}
            actionLabel="Contact"
            extraClass="mt-8"
            email={item.email}
            kind="for-sale"
            id={item.id}
          />
          <p className="m-0 mt-4">
            <Link to={`/report/for-sale/${item.id}`} className="link-muted">
              Report this post
            </Link>
          </p>
        </Container>
      </article>
      <SimilarPosts kind="for-sale" excludeId={item.id} />
    </main>
  );
}
