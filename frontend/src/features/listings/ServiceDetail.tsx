import { useEffect, useRef, useState } from "react";
import { Link, Navigate, useParams } from "react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Container,
  ListingLogo,
  Prose,
  TagList,
  formatTimeSince,
  ErrorMessage,
  useDocumentTitle,
} from "../../shared";
import { serviceDetailQueryOptions } from "./queries";
import { DetailSkeleton } from "./DetailSkeleton";
import { SimilarPosts } from "../feed";
import {
  formatInstagram,
  formatKakaoTalk,
  formatWhatsApp,
  safeHttpUrl,
} from "./serviceContacts";

function CopyButton({ value }: { value: string }) {
  const [status, setStatus] = useState("");
  const timerRef = useRef<number | null>(null);
  const lastMessageRef = useRef("");

  useEffect(() => {
    return () => {
      if (timerRef.current !== null) {
        window.clearTimeout(timerRef.current);
      }
    };
  }, []);

  function report(ok: boolean) {
    if (timerRef.current !== null) {
      window.clearTimeout(timerRef.current);
    }
    let message = ok ? "Copied" : "Copy failed";
    if (message === lastMessageRef.current) {
      message += "\u00A0";
    }
    lastMessageRef.current = message;
    setStatus(message);
    timerRef.current = window.setTimeout(() => {
      setStatus("");
      timerRef.current = null;
    }, 2000);
  }

  async function handleCopy() {
    try {
      await navigator.clipboard.writeText(value);
      report(true);
    } catch {
      report(false);
    }
  }

  return (
    <span className="ml-2 inline-flex items-center gap-2 align-middle">
      <button
        type="button"
        className="btn-copy"
        onClick={() => {
          void handleCopy();
        }}
      >
        Copy
      </button>
      <span role="status" className="text-meta">
        {status}
      </span>
    </span>
  );
}

export function ServiceDetail() {
  const { id } = useParams<{ id: string }>();

  const queryClient = useQueryClient();

  const {
    data: service,
    isPending,
    error,
    refetch,
  } = useQuery(serviceDetailQueryOptions(queryClient, id));

  useDocumentTitle(service?.company);

  if (isPending) {
    return <DetailSkeleton kind="service" />;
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

  if (!service) {
    return <Navigate to="/?kind=service" replace />;
  }

  const paragraphs = service.blurb.split("\n").filter(Boolean);
  const detailTags: string[] = [...service.tags];
  if (service.location && !detailTags.includes(service.location)) {
    detailTags.push(service.location);
  }
  const webpage = safeHttpUrl(service.webpage);
  const kakaoTalk = formatKakaoTalk(service.kakaoTalk);
  const whatsApp = formatWhatsApp(service.whatsApp);
  const instagram = formatInstagram(service.instagram);

  return (
    <main>
      <article className="pt-5 pb-20 md:pt-7">
        <Container narrow>
          <div className="mb-5 flex items-start gap-5">
            <ListingLogo src={service.logo} />
            <div className="min-w-0 flex-1">
              <h1 className="heading-page m-0">{service.company}</h1>
              <p className="text-meta m-0 mt-2">
                {formatTimeSince(service.createdAt)}
              </p>
              <TagList tags={detailTags} extraClass="mt-3" />
            </div>
          </div>
          <Prose paragraphs={paragraphs} />
          <div className="text-intro mt-8 flex flex-col gap-2">
            {service.location ? (
              <p className="m-0">
                <span className="text-emphasis">Location:</span>{" "}
                {service.location}
              </p>
            ) : null}
            {webpage ? (
              <p className="m-0">
                <span className="text-emphasis">Website:</span>{" "}
                <a
                  href={webpage}
                  className="link-body"
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  {webpage}
                </a>
              </p>
            ) : null}
            {service.contact ? (
              <p className="m-0">
                <span className="text-emphasis">Email:</span>{" "}
                <a href={`mailto:${service.contact}`} className="link-body">
                  {service.contact}
                </a>
              </p>
            ) : null}
            {kakaoTalk ? (
              <p className="m-0">
                <span className="text-emphasis">KakaoTalk:</span>{" "}
                {kakaoTalk.kind === "link" ? (
                  <a
                    href={kakaoTalk.href}
                    className="link-body"
                    target="_blank"
                    rel="noopener noreferrer"
                  >
                    {kakaoTalk.label}
                  </a>
                ) : (
                  <>
                    <span>{kakaoTalk.value}</span>
                    <CopyButton value={kakaoTalk.value} />
                  </>
                )}
              </p>
            ) : null}
            {whatsApp ? (
              <p className="m-0">
                <span className="text-emphasis">WhatsApp:</span>{" "}
                <a
                  href={whatsApp.href}
                  className="link-body"
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  {whatsApp.label}
                </a>
              </p>
            ) : null}
            {instagram ? (
              <p className="m-0">
                <span className="text-emphasis">Instagram:</span>{" "}
                <a
                  href={instagram.href}
                  className="link-body"
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  {instagram.label}
                </a>
              </p>
            ) : null}
          </div>
          <p className="m-0 mt-4">
            <Link to={`/report/service/${service.id}`} className="link-muted">
              Report this post
            </Link>
          </p>
        </Container>
      </article>
      <SimilarPosts kind="service" excludeId={service.id} />
    </main>
  );
}
