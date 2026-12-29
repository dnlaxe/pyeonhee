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
  type PendingUpload,
  type ServiceFields,
} from "./api";
import { validateService, type ServiceErrors } from "./validation";
import { PinField } from "./PinField";
import { useFinalizeListing } from "./useFinalizeListing";

type ServiceDraft = {
  company: string;
  category: string;
  location: string;
  address: string;
  email: string;
  contactEmail: string;
  webpage: string;
  kakaoTalk: string;
  whatsApp: string;
  instagram: string;
  message: string;
  pinned: boolean;
  method: string;
};

function readServiceDraft(): ServiceDraft | null {
  const raw = sessionStorage.getItem("serviceDraft");
  if (!raw) return null;
  try {
    return JSON.parse(raw);
  } catch {
    return null;
  }
}

export function ServicePostForm() {
  const photoRules = formRules.service.photos;
  const MAX_PHOTOS = photoRules.max;
  const [draft] = useState(readServiceDraft);
  const pinsEnabled = formRules.payment.pinsEnabled;
  const [pinned, setPinned] = useState(
    () => pinsEnabled && (draft?.pinned ?? false),
  );
  const paymentMethodId = useId();
  const { photos, addPhotos, removePhoto } = usePhotoFiles(photoRules);
  const [errors, setErrors] = useState<ServiceErrors>({});
  const [submitted, setSubmitted] = useState(false);
  const [fields, setFields] = useState<ServiceDraft | null>(null);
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
  } = useFinalizeListing("service", "serviceDraft", () => setReady(false));

  const mutation = useMutation({
    mutationFn: async ({
      fields,
      botCheckToken,
      file,
    }: {
      fields: ServiceFields;
      botCheckToken: string;
      file?: File;
    }) => {
      const created = await createListing<ServiceErrors>(
        "/services",
        {
          company: fields.company,
          category: fields.category,
          location: fields.location,
          address: fields.address,
          email: fields.email,
          contactEmail: fields.contactEmail,
          webpage: fields.webpage,
          kakaoTalk: fields.kakaoTalk,
          whatsApp: fields.whatsApp,
          instagram: fields.instagram,
          message: fields.message,
          logo: file ? toPhotoSpec(file) : undefined,
          pinned: fields.pinned,
        },
        botCheckToken,
      );
      if (created.kind !== "created") return created;

      if (file) {
        const upload = created.uploads[0];
        if (!upload) throw new Error("Missing upload URL.");
        setIsUploadingPhotos(true);
        const remaining = await uploadAllPhotos([
          { file, uploadUrl: upload.uploadUrl },
        ]);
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

  function submitService(botCheckToken: string) {
    if (!fields) return;
    setBotCheckError("");
    setFailedUpload(null);
    resetPublish();
    mutation.mutate(
      {
        fields,
        botCheckToken,
        file: photos[0]?.file,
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
        if (photoError) next.logo = photoError;
        else delete next.logo;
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
          const next = validateService(data);
          setSubmitted(true);
          setErrors(next);
          if (Object.keys(next).length > 0) {
            focusFirstInvalid(e.currentTarget);
            return;
          }
          resetPublish();
          setFields({
            company: String(data.get("company") ?? ""),
            category: String(data.get("category") ?? ""),
            location: String(data.get("location") ?? ""),
            address: String(data.get("address") ?? ""),
            email: String(data.get("email") ?? ""),
            contactEmail: String(data.get("contactEmail") ?? ""),
            webpage: String(data.get("webpage") ?? ""),
            kakaoTalk: String(data.get("kakaoTalk") ?? ""),
            whatsApp: String(data.get("whatsApp") ?? ""),
            instagram: String(data.get("instagram") ?? ""),
            message: String(data.get("message") ?? ""),
            pinned: pinsEnabled && data.get("pinned") === "on",
            method: String(data.get("method") ?? ""),
          });
          setReady(true);
        }}
        onChange={(e) => {
          if (!submitted) return;
          const data = new FormData(e.currentTarget);
          setErrors(validateService(data));
        }}
      >
        <fieldset
          disabled={ready}
          className="field-fieldset m-0 flex min-w-0 flex-col gap-5 p-0"
        >
          <FormField
            label="Your email:"
            error={errors.email}
            hintId="service-email-hint"
            hint={formRules.service.copy.hints.email}
          >
            <TextInput
              type="email"
              name="email"
              inputMode="email"
              autoComplete="email"
              autoCorrect="off"
              autoCapitalize="none"
              spellCheck={false}
              required
              aria-describedby="service-email-hint"
              invalid={Boolean(errors.email)}
              defaultValue={draft?.email ?? ""}
            />
          </FormField>
          <FormField label="Company name:" error={errors.company}>
            <TextInput
              type="text"
              name="company"
              autoComplete="organization"
              required
              defaultValue={draft?.company ?? ""}
              invalid={Boolean(errors.company)}
            />
          </FormField>
          <FormField label="Service:" error={errors.category}>
            <SelectInput
              name="category"
              required
              defaultValue={draft?.category ?? ""}
              invalid={Boolean(errors.category)}
            >
              <option value="" disabled>
                Select…
              </option>
              {formRules.service.category.options.map((tag) => (
                <option key={tag} value={tag}>
                  {tag}
                </option>
              ))}
            </SelectInput>
          </FormField>

          <PhotoUpload
            label="Attach photo:"
            error={errors.logo}
            photos={photos}
            max={MAX_PHOTOS}
            accept={photoRules.allowedTypes.join(",")}
            onChange={handlePhotosChange}
            onRemove={removePhoto}
          />

          <FormField
            label="Location:"
            error={errors.location}
            hintId="service-location-hint"
            hint={formRules.service.copy.hints.location}
          >
            <TextInput
              type="text"
              name="location"
              required
              maxLength={formRules.service.location.maxLength}
              placeholder={formRules.service.copy.placeholders.location}
              aria-describedby="service-location-hint"
              invalid={Boolean(errors.location)}
              defaultValue={draft?.location ?? ""}
            />
          </FormField>
          <FormField
            label="Address:"
            error={errors.address}
            hintId="service-address-hint"
            hint={formRules.service.copy.hints.address}
          >
            <TextInput
              type="text"
              name="address"
              autoComplete="street-address"
              maxLength={formRules.service.address.maxLength}
              placeholder={formRules.service.copy.placeholders.address}
              aria-describedby="service-address-hint"
              invalid={Boolean(errors.address)}
              defaultValue={draft?.address ?? ""}
            />
          </FormField>
          <fieldset className="field-fieldset m-0 flex min-w-0 flex-col gap-5 p-0">
            <legend className="field-label mb-1 p-0">
              How customers can reach you:
            </legend>
            <div className="flex flex-col gap-1">
              <p className="text-meta m-0">
                Shown on your listing. Add at least one.
              </p>
              {errors.contact ? (
                <span id="service-contact-error" className="field-error">
                  {errors.contact}
                </span>
              ) : null}
            </div>
            <FormField label="Public email:" error={errors.contactEmail}>
              <TextInput
                type="email"
                name="contactEmail"
                inputMode="email"
                autoComplete="email"
                autoCorrect="off"
                autoCapitalize="none"
                spellCheck={false}
                aria-describedby={
                  errors.contact ? "service-contact-error" : undefined
                }
                invalid={Boolean(errors.contactEmail || errors.contact)}
                defaultValue={draft?.contactEmail ?? ""}
              />
            </FormField>
            <FormField label="Webpage link:" error={errors.webpage}>
              <TextInput
                type="url"
                name="webpage"
                inputMode="url"
                autoComplete="url"
                autoCorrect="off"
                autoCapitalize="none"
                spellCheck={false}
                placeholder="https://"
                aria-describedby={
                  errors.contact ? "service-contact-error" : undefined
                }
                invalid={Boolean(errors.webpage || errors.contact)}
                defaultValue={draft?.webpage ?? ""}
              />
            </FormField>
            <FormField label="KakaoTalk:" error={errors.kakaoTalk}>
              <TextInput
                type="text"
                name="kakaoTalk"
                autoCorrect="off"
                autoCapitalize="none"
                spellCheck={false}
                placeholder="ID or https://pf.kakao.com/..."
                aria-describedby={
                  errors.contact ? "service-contact-error" : undefined
                }
                invalid={Boolean(errors.kakaoTalk || errors.contact)}
                defaultValue={draft?.kakaoTalk ?? ""}
              />
            </FormField>
            <FormField label="WhatsApp:" error={errors.whatsApp}>
              <TextInput
                type="text"
                name="whatsApp"
                autoComplete="tel"
                autoCorrect="off"
                autoCapitalize="none"
                spellCheck={false}
                placeholder="+82-10-1234-5678 or https://wa.me/..."
                aria-describedby={
                  errors.contact ? "service-contact-error" : undefined
                }
                invalid={Boolean(errors.whatsApp || errors.contact)}
                defaultValue={draft?.whatsApp ?? ""}
              />
            </FormField>
            <FormField label="Instagram:" error={errors.instagram}>
              <TextInput
                type="text"
                name="instagram"
                autoCorrect="off"
                autoCapitalize="none"
                spellCheck={false}
                placeholder="@handle or https://instagram.com/..."
                aria-describedby={
                  errors.contact ? "service-contact-error" : undefined
                }
                invalid={Boolean(errors.instagram || errors.contact)}
                defaultValue={draft?.instagram ?? ""}
              />
            </FormField>
          </fieldset>
          <FormField label="Message:" error={errors.message}>
            <TextareaInput
              name="message"
              rows={8}
              required
              invalid={Boolean(errors.message)}
              defaultValue={draft?.message ?? ""}
            />
          </FormField>

          {pinsEnabled ? (
            <>
              <PinField
                label="Show at the top of English services"
                durationLabel={formRules.service.copy.durationLabel}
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
          onSubmit={submitService}
          pending={mutation.isPending}
          error={botCheckError || mutation.error?.message || ""}
        />
      ) : null}
    </>
  );
}
