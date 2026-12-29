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
  type WorkFields,
  type PendingUpload,
} from "./api";
import { validateWork, type WorkErrors } from "./validation";
import { PinField } from "./PinField";
import { useFinalizeListing } from "./useFinalizeListing";

type WorkDraft = {
  email: string;
  emailOption: string;
  title: string;
  location: string;
  employmentType: string;
  track: "Teaching" | "Non-teaching" | "";
  area: string;
  korean: string;
  description: string;
  pinned: boolean;
  method: string;
};

function readWorkDraft(): WorkDraft | null {
  const raw = sessionStorage.getItem("workDraft");
  if (!raw) return null;
  try {
    return JSON.parse(raw);
  } catch {
    return null;
  }
}

export function WorkPostForm() {
  const [draft] = useState(readWorkDraft);
  const [track, setTrack] = useState<"Teaching" | "Non-teaching" | "">(
    draft?.track ?? "",
  );
  const pinsEnabled = formRules.payment.pinsEnabled;
  const [pinned, setPinned] = useState(
    () => pinsEnabled && (draft?.pinned ?? false),
  );
  const paymentMethodId = useId();
  const [errors, setErrors] = useState<WorkErrors>({});
  const [submitted, setSubmitted] = useState(false);
  const areas = track === "" ? [] : formRules.work.track.options[track];
  const [ready, setReady] = useState(false);
  const formRef = useRef<HTMLFormElement>(null);
  const {
    finalize,
    retryPublish,
    resetPublish,
    isPublishing,
    publishError,
    failedPublishId,
  } = useFinalizeListing("work", "workDraft", () => setReady(false));

  const photoRules = formRules.work.photos;
  const MAX_PHOTOS = photoRules.max;
  const { photos, addPhotos, removePhoto } = usePhotoFiles(photoRules);

  const [fields, setFields] = useState<WorkDraft | null>(null);
  const [botCheckError, setBotCheckError] = useState("");
  const [isUploadingPhotos, setIsUploadingPhotos] = useState(false);
  const [failedUpload, setFailedUpload] = useState<{
    id: string;
    remaining: PendingUpload[];
  } | null>(null);

  const mutation = useMutation({
    mutationFn: async ({
      fields,
      botCheckToken,
      file,
    }: {
      fields: WorkFields;
      botCheckToken: string;
      file?: File;
    }) => {
      const created = await createListing<WorkErrors>(
        "/work",
        {
          email: fields.email,
          emailOption: fields.emailOption,
          title: fields.title,
          location: fields.location,
          employmentType: fields.employmentType,
          track: fields.track,
          area: fields.area,
          korean: fields.korean,
          description: fields.description,
          pinned: fields.pinned,
          logo: file ? toPhotoSpec(file) : undefined,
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

  function submitWork(botCheckToken: string) {
    if (!fields) return;
    setBotCheckError("");
    setFailedUpload(null);
    resetPublish();
    mutation.mutate(
      { fields, botCheckToken, file: photos[0]?.file },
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
          const next = validateWork(data);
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
            employmentType: String(data.get("employmentType") ?? ""),
            track: String(data.get("track") ?? "") as
              "Teaching" | "Non-teaching" | "",
            area: String(data.get("area") ?? ""),
            korean: String(data.get("korean") ?? ""),
            description: String(data.get("description") ?? ""),
            pinned: pinsEnabled && data.get("pinned") === "on",
            method: String(data.get("method") ?? ""),
          });
          setReady(true);
        }}
        onChange={(e) => {
          if (!submitted) return;
          const data = new FormData(e.currentTarget);
          if (
            e.target instanceof HTMLSelectElement &&
            e.target.name === "track"
          ) {
            data.set("area", "");
          }
          setErrors(validateWork(data));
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
            options={formRules.work.emailOption.options}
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

          <PhotoUpload
            label="Attach photo:"
            error={errors.logo}
            photos={photos}
            max={MAX_PHOTOS}
            accept={photoRules.allowedTypes.join(",")}
            onChange={handlePhotosChange}
            onRemove={removePhoto}
          />

          <FormField label="Location:" error={errors.location}>
            <TextInput
              type="text"
              name="location"
              required
              maxLength={formRules.work.location.maxLength}
              placeholder={formRules.work.copy.placeholders.location}
              defaultValue={draft?.location ?? ""}
              invalid={Boolean(errors.location)}
            />
          </FormField>

          <FormField label="Employment type:" error={errors.employmentType}>
            <SelectInput
              name="employmentType"
              required
              defaultValue={draft?.employmentType ?? ""}
              invalid={Boolean(errors.employmentType)}
            >
              <option value="" disabled>
                Select…
              </option>
              {formRules.work.employmentType.options.map((t) => (
                <option key={t} value={t}>
                  {t}
                </option>
              ))}
            </SelectInput>
          </FormField>

          <FormField label="Teaching / non-teaching:" error={errors.track}>
            <SelectInput
              name="track"
              required
              value={track}
              invalid={Boolean(errors.track)}
              onChange={(e) =>
                setTrack(e.target.value as "Teaching" | "Non-teaching" | "")
              }
            >
              <option value="" disabled>
                Select…
              </option>
              {Object.keys(formRules.work.track.options).map((t) => (
                <option key={t} value={t}>
                  {t}
                </option>
              ))}
            </SelectInput>
          </FormField>

          <FormField label="Work area:" error={errors.area}>
            <SelectInput
              name="area"
              required
              disabled={!track}
              key={track || "none"}
              defaultValue={draft?.area ?? ""}
              invalid={Boolean(errors.area)}
            >
              <option value="" disabled>
                {track ? "Select…" : "Select teaching / non-teaching first"}
              </option>
              {track &&
                areas.map((a) => (
                  <option key={a} value={a}>
                    {a}
                  </option>
                ))}
            </SelectInput>
          </FormField>

          <FormField label="Korean requirement:" error={errors.korean}>
            <SelectInput
              name="korean"
              required
              defaultValue={draft?.korean ?? ""}
              invalid={Boolean(errors.korean)}
            >
              <option value="" disabled>
                Select…
              </option>
              {formRules.work.korean.options.map((k) => (
                <option key={k} value={k}>
                  {k}
                </option>
              ))}
            </SelectInput>
          </FormField>

          <FormField label="Post description:" error={errors.description}>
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
                label="Show at the top of work"
                durationLabel={formRules.work.copy.durationLabel}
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
          onSubmit={submitWork}
          pending={mutation.isPending}
          error={botCheckError || mutation.error?.message || ""}
        />
      ) : null}
    </>
  );
}
