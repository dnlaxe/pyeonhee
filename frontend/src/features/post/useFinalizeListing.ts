import { useState } from "react";
import { useNavigate } from "react-router";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { listingsQueryOptions } from "../listings";
import type { ListingKind } from "../listings/types";
import { publishListing } from "./api";

export function useFinalizeListing(kind: ListingKind, draftKey: string) {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [failedPublishId, setFailedPublishId] = useState<string | null>(null);

  const publish = useMutation({
    mutationFn: (id: string) => publishListing(kind, id),
    onSuccess: (_data, id) => {
      setFailedPublishId(null);
      sessionStorage.removeItem(draftKey);
      if (sessionStorage.getItem("payTarget") === kind) {
        sessionStorage.removeItem("payTarget");
      }
      void queryClient.invalidateQueries({
        queryKey: listingsQueryOptions().queryKey,
      });
      navigate(`/post/published/${kind}/${id}`, { replace: true });
    },
    onError: (_err, id) => {
      setFailedPublishId(id);
    },
  });

  function finalize(id: string, draft: { pinned: boolean }) {
    if (draft.pinned) {
      sessionStorage.setItem(draftKey, JSON.stringify({ ...draft, id }));
      sessionStorage.setItem("payTarget", kind);
      navigate(`/pay/${kind}/${id}`);
      return;
    }
    setFailedPublishId(null);
    publish.mutate(id);
  }

  function retryPublish() {
    if (!failedPublishId) return;
    publish.mutate(failedPublishId);
  }

  function resetPublish() {
    setFailedPublishId(null);
    publish.reset();
  }

  return {
    finalize,
    retryPublish,
    resetPublish,
    isPublishing: publish.isPending,
    publishError: publish.error,
    failedPublishId,
  };
}
