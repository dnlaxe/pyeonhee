import { useEffect, type ReactNode } from "react";
import { useParams, useSearchParams } from "react-router";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Button, Container, ErrorMessage, useDocumentTitle } from "../../shared";
import { AppError, throwIfNotOk } from "../../lib/httpError";
import { formRules } from "../../config";
import { listingsQueryOptions } from "../listings";
import type { ListingKind } from "../listings/types";
import { PaymentStep } from "./PaymentStep";
import type { Order } from "./types";

function unexpectedKind(kind: never): never {
  throw new Error(`unexpected pay kind: ${String(kind)}`);
}

type PayDraft = {
  kind: ListingKind;
  title: string;
  id: string;
  cancelTo: string;
};

const draftSources = [
  { key: "serviceDraft", kind: "service", titleField: "company", cancelTo: "/post/service" },
  { key: "forSaleDraft", kind: "for-sale", titleField: "title", cancelTo: "/post/for-sale" },
  { key: "workDraft", kind: "work", titleField: "title", cancelTo: "/post/work" },
] as const;

function readDraft(): PayDraft | null {
  const target = sessionStorage.getItem("payTarget");
  const source = draftSources.find((source) => source.kind === target);
  if (!source) return null;

  const raw = sessionStorage.getItem(source.key);
  if (!raw) return null;

  let stashedFormData: Record<string, string | undefined>;
  try {
    stashedFormData = JSON.parse(raw) as Record<string, string | undefined>;
  } catch {
    return null;
  }

  const id = stashedFormData.id;
  const title = stashedFormData[source.titleField];
  if (!id) return null;

  return {
    kind: source.kind,
    title: title ?? "",
    id,
    cancelTo: source.cancelTo,
  };
}

function resolveDraft(kindParam?: string, idParam?: string): PayDraft | null {
  const source = draftSources.find((s) => s.kind === kindParam);
  if (source && idParam) {
    const stored = readDraft();
    const title =
      stored &&
      stored.kind === source.kind &&
      stored.id === idParam &&
      stored.title
        ? stored.title
        : `your ${source.kind} post`;
    return {
      kind: source.kind,
      id: idParam,
      title,
      cancelTo: source.cancelTo,
    };
  }
  return readDraft();
}

function payUrl(path: string, kind: ListingKind, id: string) {
  const q = new URLSearchParams({ kind, id });
  return `${window.location.origin}${path}?${q}`;
}

async function checkout(draft: PayDraft): Promise<Order> {
  const res = await fetch("/api/payments/checkout", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ kind: draft.kind, id: draft.id }),
  });
  if (res.status === 422) {
    throw new AppError(
      "Your photo didn't finish uploading. Return to the form and try again.",
      {
        tone: "warning",
        title: "Photo upload missing",
        status: 422,
      },
    );
  }
  if (res.status === 410) {
    throw new AppError(
      "This post draft has expired. Return to the form to submit again.",
      {
        tone: "warning",
        title: "Draft expired",
        status: 410,
      },
    );
  }
  if (res.status === 409) {
    throw new AppError(
      "This post is already live or another payment attempt was just started. Refresh or check your post before trying again.",
      {
        tone: "warning",
        title: "Payment unavailable",
        status: 409,
      },
    );
  }
  throwIfNotOk(res);
  return (await res.json()) as Order;
}

type ConfirmVars = {
  kind: ListingKind;
  id: string;
  orderId: string;
  paymentKey: string;
  amount: number;
};

function draftKeyFor(kind: ListingKind): string {
  switch (kind) {
    case "work":
      return "workDraft";
    case "for-sale":
      return "forSaleDraft";
    case "service":
      return "serviceDraft";
    default:
      return unexpectedKind(kind);
  }
}

async function confirmPayment(body: ConfirmVars): Promise<ListingKind> {
  const res = await fetch("/api/payments/confirm", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (res.status === 402) {
    throw new AppError("Your payment was declined. Please try again.", {
      tone: "warning",
      title: "Payment declined",
      status: 402,
    });
  }
  throwIfNotOk(res);
  return body.kind;
}

const inFlightConfirms = new Map<string, Promise<ListingKind>>();

function confirmPaymentOnce(body: ConfirmVars): Promise<ListingKind> {
  const key = `${body.kind}:${body.id}:${body.orderId}:${body.paymentKey}:${body.amount}`;
  const existing = inFlightConfirms.get(key);
  if (existing) return existing;

  const promise = confirmPayment(body).finally(() => {
    inFlightConfirms.delete(key);
  });
  inFlightConfirms.set(key, promise);
  return promise;
}

function PayLayout({ title, children }: { title: string; children: ReactNode }) {
  useDocumentTitle(title);

  return (
    <main>
      <article className="py-8 pb-20 md:py-10">
        <Container narrow extraClass="flex flex-col gap-4">
          <h1 className="heading-page m-0">{title}</h1>
          {children}
        </Container>
      </article>
    </main>
  );
}

export function PayPage() {
  const { kind, id } = useParams<{ kind?: string; id?: string }>();
  const draft = resolveDraft(kind, id);
  const start = useMutation({ mutationFn: checkout });

  if (!formRules.payment.pinsEnabled) {
    return (
      <PayLayout title="Payment">
        <p className="text-intro m-0">
          Pinned posts and payments are not available right now. All posts can
          be published for free.
        </p>
        <div>
          <Button to="/post">Post for free</Button>
        </div>
      </PayLayout>
    );
  }

  if (!draft) {
    return (
      <PayLayout title="Payment">
        <p className="text-intro m-0">
          Start from the work, for sale, or service form.
        </p>
      </PayLayout>
    );
  }

  if (start.data) {
    return (
      <PayLayout title="Payment">
        <PaymentStep
          order={start.data}
          successUrl={payUrl("/pay/success", draft.kind, draft.id)}
          failUrl={payUrl("/pay/fail", draft.kind, draft.id)}
        />
      </PayLayout>
    );
  }

  return (
    <PayLayout title="Payment">
      <p className="text-intro m-0">Pay for {draft.title}.</p>
      {start.error && <ErrorMessage error={start.error} />}
      <div className="flex flex-wrap gap-3">
        <Button
          disabled={start.isPending}
          onClick={() => start.mutate(draft)}
        >
          {start.isPending ? "Starting…" : "Continue to payment"}
        </Button>
        <Button to={draft.cancelTo} variant="secondary">
          Cancel
        </Button>
      </div>
    </PayLayout>
  );
}

export function PaySuccessPage() {
  const [params] = useSearchParams();
  const kindParam = params.get("kind");
  const id = params.get("id") ?? "";
  const orderId = params.get("orderId") ?? "";
  const paymentKey = params.get("paymentKey") ?? "";
  const amount = Number(params.get("amount"));

  const kind: ListingKind | null =
    kindParam === "work" || kindParam === "for-sale" || kindParam === "service"
      ? kindParam
      : null;
  const complete = Boolean(kind && id && orderId && paymentKey && amount);
  const queryClient = useQueryClient();
  const confirm = useMutation({
    mutationFn: confirmPaymentOnce,
    onSuccess: (confirmedKind) => {
      sessionStorage.removeItem(draftKeyFor(confirmedKind));
      if (sessionStorage.getItem("payTarget") === confirmedKind) {
        sessionStorage.removeItem("payTarget");
      }
      return queryClient.invalidateQueries({
        queryKey: listingsQueryOptions().queryKey,
      });
    },
  });

  const { mutate } = confirm;

  useEffect(() => {
    if (!complete || !kind) return;
    mutate({ kind, id, orderId, paymentKey, amount });
  }, [complete, kind, id, orderId, paymentKey, amount, mutate]);

  if (!kind || !id || !orderId || !paymentKey || !amount) {
    return (
      <PayLayout title="Payment">
        <p className="text-intro m-0">Missing payment details.</p>
      </PayLayout>
    );
  }

  if (confirm.isIdle || confirm.isPending) {
    return (
      <PayLayout title="Payment">
        <p className="text-intro m-0">Confirming payment…</p>
      </PayLayout>
    );
  }

  if (confirm.error) {
    return (
      <PayLayout title="Payment not completed">
        <ErrorMessage error={confirm.error} />
        <div>
          <Button to={`/pay/${kind}/${id}`}>Try again</Button>
        </div>
      </PayLayout>
    );
  }

  let viewTo: string;
  let liveLabel: string;
  switch (kind) {
    case "work":
      viewTo = `/work/${id}`;
      liveLabel = "work post";
      break;
    case "for-sale":
      viewTo = `/for-sale/${id}`;
      liveLabel = "item";
      break;
    case "service":
      viewTo = `/services/${id}`;
      liveLabel = "service";
      break;
    default:
      return unexpectedKind(kind);
  }
  return (
    <PayLayout title="Thank you">
      <p className="text-intro m-0">
        Payment received. Your {liveLabel} is now live.
      </p>
      <div>
        <Button to={viewTo}>View your {liveLabel}</Button>
      </div>
    </PayLayout>
  );
}

export function PayFailPage() {
  const [params] = useSearchParams();
  const cancelled = params.get("code") === "PAY_PROCESS_CANCELED";
  const kind = params.get("kind");
  const id = params.get("id");

  if (!formRules.payment.pinsEnabled) {
    return (
      <PayLayout title="Payment">
        <p className="text-intro m-0">
          Pinned posts and payments are not available right now. All posts can
          be published for free.
        </p>
        <div>
          <Button to="/post">Post for free</Button>
        </div>
      </PayLayout>
    );
  }

  const retryTo =
    (kind === "work" || kind === "for-sale" || kind === "service") && id
      ? `/pay/${kind}/${id}`
      : "/pay";

  return (
    <PayLayout title="Payment not completed">
      <p className="text-intro m-0">
        {cancelled
          ? "You cancelled the payment."
          : "The payment did not go through."}
      </p>
      <div>
        <Button to={retryTo}>Try again</Button>
      </div>
    </PayLayout>
  );
}