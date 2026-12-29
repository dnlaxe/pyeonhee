import { useId, useRef, useState, type ChangeEvent } from "react";
import { useMutation } from "@tanstack/react-query";
import {
  BotCheck,
  Button,
  ErrorMessage,
  Form,
  focusFirstInvalid,
  FormErrorSummary,
  FormField,
  LoadingStatus,
  PhotoUpload,
  RadioGroup,
  SelectInput,
  TextareaInput,
  TextInput,
  usePhotoFiles,
} from "../../shared";
import { formRules } from "../../config";
import {
  createListing,
  toPhotoSpec,
  uploadAllPhotos,
  type ForSaleFields,
  type PendingUpload,
} from "./api";
import { validateForSale, type ForSaleErrors } from "./validation";
import { PinField } from "./PinField";
import { useFinalizeListing } from "./useFinalizeListing";

type ForSaleDraft = {
  email: string;
  emailOption: string;
  title: string;
  location: string;
  category: string;
  price: string;
  description: string;
  pinned: boolean;
  method: string;
};

function readForSaleDraft(): ForSaleDraft | null {
  const raw = sessionStorage.getItem("forSaleDraft");
  if (!raw) return null;
  try {
    return JSON.parse(raw);
  } catch {
    return null;
  }
}

export function ForSalePostForm() {
  const photoRules = formRules.forSale.photos;
  const MAX_PHOTOS = photoRules.max;
  const [draft] = useState(readForSaleDraft);
  const pinsEnabled = formRules.payment.pinsEnabled;
  const [pinned, setPinned] = useState(
    () => pinsEnabled && (draft?.pinned ?? false),
  );
  const paymentMethodId = useId();
  const { photos, addPhotos, removePhoto } = usePhotoFiles(photoRules);
  const [errors, setErrors] = useState<ForSaleErrors>({});
  const [submitted, setSubmitted] = useState(false);
  const [fields, setFields] = useState<ForSaleDraft | null>(null);
  const [ready, setReady] = useState(false);
  const [botCheckError, setBotCheckError] = useState("");
  const [isUploadingPhotos, setIsUploadingPhotos] = useState(false);
  const [failedUpload, setFailedUpload] = useState<{
    id: string;
    remaining: PendingUpload[];
  } | null>(null);
  const formRef = useRef<HTMLFormElement>(null);
  const {
    finalize,
    retryPublish,
    resetPublish,
    isPublishing,
    publishError,
    failedPublishId,
  } = useFinalizeListing("for-sale", "forSaleDraft", () => setReady(false));

  const mutation = useMutation({
    mutationFn: async ({
      fields,
      botCheckToken,
      files,
    }: {
      fields: ForSaleFields;
      botCheckToken: string;
      files: File[];
    }) => {
      const created = await createListing<ForSaleErrors>(
        "/for-sale",
        {
          email: fields.email,
          emailOption: fields.emailOption,
          title: fields.title,
          location: fields.location,
          category: fields.category,
          price: fields.price,
          description: fields.description,
          pinned: fields.pinned,
          images: files.length > 0 ? files.map(toPhotoSpec) : undefined,
        },
        botCheckToken,
      );
      if (created.kind !== "created") return created;

      if (files.length > 0) {
        if (created.uploads.length !== files.length) {
          throw new Error("Missing upload URL.");
        }
        setIsUploadingPhotos(true);
        const remaining = await uploadAllPhotos(
          files.map((file, i) => ({
            file,
            uploadUrl: created.uploads[i].uploadUrl,
          })),
        );
        if (remaining.length > 0) {
          return { kind: "uploadFailed" as const, id: created.id, remaining };
        }
      }
      return { kind: "created" as const, id: created.id };
    },
    onSettled: () => {
      setIsUploadingPhotos(false);
    },
  });

  const retryUpload = useMutation({
    mutationFn: (remaining: PendingUpload[]) => uploadAllPhotos(remaining),
  });

  function submitForSale(botCheckToken: string) {
    if (!fields) return;
    setBotCheckError("");
    setFailedUpload(null);
    resetPublish();
    mutation.mutate(
      {
        fields,
        botCheckToken,
        files: photos.map((p) => p.file),
      },
      {
        onSuccess: (result) => {
          if (result.kind === "botCheckFailed") {
            setBotCheckError("That password is wrong.");
            return;
          }
          if (result.kind === "invalid") {
            setErrors(result.errors);
            setReady(false);
            focusFirstInvalid(formRef.current);
            return;
          }
          if (result.kind === "uploadFailed") {
            setFailedUpload({ id: result.id, remaining: result.remaining });
            return;
          }
          finalize(result.id, fields);
        },
      },
    );
  }

  function handleRetryUpload() {
    if (!failedUpload || !fields) return;
    retryUpload.mutate(failedUpload.remaining, {
      onSuccess: (remaining) => {
        if (remaining.length > 0) {
          setFailedUpload({ id: failedUpload.id, remaining });
          return;
        }
        const id = failedUpload.id;
        setFailedUpload(null);
        finalize(id, fields);
      },
    });
  }

  function handlePhotosChange(e: ChangeEvent<HTMLInputElement>) {
    addPhotos(e, (photoError) => {
      setErrors((prev) => {
        const next = { ...prev };
        if (photoError) next.images = photoError;
        else delete next.images;
        return next;
      });
    });
  }

  return (
    <>
      <Form
        ref={formRef}
        noValidate
        onSubmit={(e) => {
          const data = new FormData(e.currentTarget);
          const next = validateForSale(data);
          setSubmitted(true);
          setErrors(next);
          if (Object.keys(next).length > 0) {
            focusFirstInvalid(e.currentTarget);
            return;
          }
          resetPublish();
          setFields({
            email: String(data.get("email") ?? ""),
            emailOption: String(data.get("emailOption") ?? ""),
            title: String(data.get("title") ?? ""),
            location: String(data.get("location") ?? ""),
            category: String(data.get("category") ?? ""),
            price: String(data.get("price") ?? ""),
            description: String(data.get("description") ?? ""),
            pinned: pinsEnabled && data.get("pinned") === "on",
            method: String(data.get("method") ?? ""),
          });
          setReady(true);
        }}
        onChange={(e) => {
          if (!submitted) return;
          const data = new FormData(e.currentTarget);
          setErrors(validateForSale(data));
        }}
      >
        <fieldset
          disabled={ready}
          className="field-fieldset m-0 flex min-w-0 flex-col gap-5 p-0"
        >
          <FormField label="Email address:" error={errors.email}>
            <TextInput
              type="email"
              name="email"
              inputMode="email"
              autoComplete="email"
              autoCorrect="off"
              autoCapitalize="none"
              spellCheck={false}
              required
              defaultValue={draft?.email ?? ""}
              invalid={Boolean(errors.email)}
            />
          </FormField>

          <RadioGroup
            legend="Ways to be contacted:"
            name="emailOption"
            options={formRules.forSale.emailOption.options}
            defaultValue={draft?.emailOption === "show" ? "show" : "hide"}
            error={errors.emailOption}
          />

          <FormField label="Post title:" error={errors.title}>
            <TextInput
              type="text"
              name="title"
              required
              defaultValue={draft?.title ?? ""}
              invalid={Boolean(errors.title)}
            />
          </FormField>
          <FormField
            label="Location:"
            error={errors.location}
            hintId="for-sale-location-hint"
            hint={formRules.forSale.copy.hints.location}
          >
            <TextInput
              type="text"
              name="location"
              required
              maxLength={formRules.forSale.location.maxLength}
              placeholder={formRules.forSale.copy.placeholders.location}
              aria-describedby="for-sale-location-hint"
              defaultValue={draft?.location ?? ""}
              invalid={Boolean(errors.location)}
            />
          </FormField>
          <FormField label="Category:" error={errors.category}>
            <SelectInput
              name="category"
              required
              defaultValue={
                draft?.category &&
                formRules.forSale.category.options.some(
                  (c) => c === draft.category,
                )
                  ? draft.category
                  : ""
              }
              invalid={Boolean(errors.category)}
            >
              <option value="" disabled>
                Select…
              </option>
              {formRules.forSale.category.options.map((c) => (
                <option key={c} value={c}>
                  {c}
                </option>
              ))}
            </SelectInput>
          </FormField>

          <FormField label="Price:" error={errors.price}>
            <TextInput
              type="text"
              name="price"
              required
              placeholder="e.g. ₩50,000, Free, or Negotiable"
              defaultValue={draft?.price ?? ""}
              invalid={Boolean(errors.price)}
            />
          </FormField>

          <PhotoUpload
            label="Attach photos:"
            error={errors.images}
            photos={photos}
            max={MAX_PHOTOS}
            accept={photoRules.allowedTypes.join(",")}
            multiple
            onChange={handlePhotosChange}
            onRemove={removePhoto}
          />

          <FormField label="Description:" error={errors.description}>
            <TextareaInput
              name="description"
              rows={8}
              required
              defaultValue={draft?.description ?? ""}
              invalid={Boolean(errors.description)}
            />
          </FormField>

          {pinsEnabled ? (
            <>
              <PinField
                label="Show at the top of for sale"
                durationLabel={formRules.forSale.copy.durationLabel}
                checked={pinned}
                onChange={setPinned}
                controlsId={paymentMethodId}
              />

              {pinned ? (
                <div id={paymentMethodId}>
                  <RadioGroup
                    legend="How to pay:"
                    name="method"
                    options={formRules.payment.options}
                    defaultValue={draft?.method || "mock"}
                  />
                </div>
              ) : null}
            </>
          ) : null}
        </fieldset>

        {!ready ? (
          <div className="mt-2 flex flex-col gap-2">
            {publishError && <ErrorMessage error={publishError} />}
            <FormErrorSummary count={Object.keys(errors).length} />
            <Button type="submit">
              {pinsEnabled && pinned
                ? `Continue to payment (${formRules.payment.pinFeeLabel})`
                : "Publish for free"}
            </Button>
          </div>
        ) : null}
      </Form>
      {ready && fields && failedPublishId ? (
        <div className="pt-6 flex flex-col gap-3" role="status">
          {publishError && <ErrorMessage error={publishError} />}
          <div className="flex flex-wrap gap-3">
            <Button
              type="button"
              disabled={isPublishing}
              onClick={retryPublish}
            >
              {isPublishing ? "Checking for spam…" : "Retry publishing"}
            </Button>
            <Button
              type="button"
              variant="secondary"
              disabled={isPublishing}
              onClick={() => {
                resetPublish();
                setReady(false);
              }}
            >
              Edit post
            </Button>
          </div>
        </div>
      ) : ready && fields && failedUpload ? (
        <div className="pt-6 flex flex-col gap-3">
          <p className="text-tone-danger m-0">
            Photo upload failed. Your post is saved — retry uploading below.
          </p>
          <Button
            type="button"
            disabled={retryUpload.isPending}
            onClick={handleRetryUpload}
          >
            {retryUpload.isPending ? "Uploading…" : "Retry photo upload"}
          </Button>
        </div>
      ) : ready && fields && isUploadingPhotos ? (
        <LoadingStatus label="Uploading photos…" extraClass="pt-6" />
      ) : ready && fields && isPublishing ? (
        <LoadingStatus label="Checking for spam…" extraClass="pt-6" />
      ) : ready && fields ? (
        <BotCheck
          onSubmit={submitForSale}
          pending={mutation.isPending}
          error={botCheckError || mutation.error?.message || ""}
        />
      ) : null}
    </>
  );
}
