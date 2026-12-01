import { useEffect, useRef, useState } from "react";
import { LogoPlaceholder, Skeleton, useImageStatus } from "../../shared";
import styles from "./MediaGallery.module.css";

function CloseIcon() {
  return (
    <svg
      className={styles.chevron}
      width="14"
      height="14"
      viewBox="0 0 14 14"
      aria-hidden
    >
      <path
        d="M3 3l8 8M11 3l-8 8"
        fill="none"
        stroke="currentColor"
        strokeWidth="2"
        strokeLinecap="round"
      />
    </svg>
  );
}

function Chevron({ dir }: { dir: "left" | "right" }) {
  return (
    <svg
      className={styles.chevron}
      width="14"
      height="14"
      viewBox="0 0 14 14"
      aria-hidden
    >
      {dir === "left" ? (
        <path
          d="M9 2L4 7l5 5"
          fill="none"
          stroke="currentColor"
          strokeWidth="2"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
      ) : (
        <path
          d="M5 2l5 5-5 5"
          fill="none"
          stroke="currentColor"
          strokeWidth="2"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
      )}
    </svg>
  );
}

type MediaGalleryProps = {
  images?: string[];
};

export function MediaGallery({ images = [] }: MediaGalleryProps) {
  const [zoomed, setZoomed] = useState(false);
  const [photoIndex, setPhotoIndex] = useState(0);
  const dialogRef = useRef<HTMLDialogElement>(null);

  const photo = images[photoIndex] ?? images[0] ?? "";
  const hasMany = images.length > 1;
  const { status, imgRef, onLoad, onError } = useImageStatus(photo);
  const photoReady = status === "loaded";
  const showPlaceholder = status === "empty" || status === "error";

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!zoomed || !dialog || images.length === 0) return;

    if (!dialog.open) {
      dialog.showModal();
    }

    const onKey = (e: KeyboardEvent) => {
      if (images.length <= 1) return;
      if (e.key === "ArrowLeft") {
        setPhotoIndex((i) => (i - 1 + images.length) % images.length);
      }
      if (e.key === "ArrowRight") {
        setPhotoIndex((i) => (i + 1) % images.length);
      }
    };

    dialog.addEventListener("keydown", onKey);

    // Fallback light-dismiss for browsers without closedby="any" (e.g. Safari)
    let removeOutsideDismiss: (() => void) | undefined;
    if (!("closedBy" in HTMLDialogElement.prototype)) {
      const isOutside = (e: PointerEvent) => {
        const r = dialog.getBoundingClientRect();
        return (
          e.clientX < r.left ||
          e.clientX > r.right ||
          e.clientY < r.top ||
          e.clientY > r.bottom
        );
      };
      let pressedOutside = false;
      const onPointerDown = (e: PointerEvent) => {
        pressedOutside = isOutside(e);
      };
      const onPointerUp = (e: PointerEvent) => {
        if (pressedOutside && isOutside(e)) dialog.close();
      };
      dialog.addEventListener("pointerdown", onPointerDown);
      dialog.addEventListener("pointerup", onPointerUp);
      removeOutsideDismiss = () => {
        dialog.removeEventListener("pointerdown", onPointerDown);
        dialog.removeEventListener("pointerup", onPointerUp);
      };
    }

    return () => {
      dialog.removeEventListener("keydown", onKey);
      removeOutsideDismiss?.();
      if (dialog.open) dialog.close();
    };
  }, [zoomed, images.length]);

  function prevPhoto() {
    setPhotoIndex((i) => (i - 1 + images.length) % images.length);
  }

  function nextPhoto() {
    setPhotoIndex((i) => (i + 1) % images.length);
  }

  return (
    <>
      <div className={styles.mediaWrap}>
        {!showPlaceholder ? (
          <button
            type="button"
            className={styles.mediaFrame}
            onClick={() => setZoomed(true)}
            aria-label="View larger image"
          >
            {status === "loading" ? (
              <Skeleton media extraClass="size-full" />
            ) : null}
            <img
              key={photo}
              ref={imgRef}
              src={photo}
              alt=""
              className={photoReady ? styles.image : styles.imagePending}
              onLoad={onLoad}
              onError={onError}
            />
          </button>
        ) : (
          <div className={`${styles.mediaFrame} ${styles.mediaFrameEmpty}`}>
            <LogoPlaceholder />
          </div>
        )}
        {hasMany && (
          <>
            <button
              type="button"
              className={`${styles.navBtn} ${styles.navPrev}`}
              onClick={prevPhoto}
              aria-label="Previous photo"
            >
              <Chevron dir="left" />
            </button>
            <button
              type="button"
              className={`${styles.navBtn} ${styles.navNext}`}
              onClick={nextPhoto}
              aria-label="Next photo"
            >
              <Chevron dir="right" />
            </button>
            <p className={styles.counter}>
              {photoIndex + 1} / {images.length}
            </p>
          </>
        )}
      </div>

      <dialog
        ref={dialogRef}
        closedby="any"
        className={styles.lightbox}
        aria-label="Enlarged image"
        onClose={() => setZoomed(false)}
      >
        {zoomed && photo && !showPlaceholder ? (
          <div className={styles.lightboxStage}>
            <img src={photo} alt="" className={styles.lightboxImage} />
            <button
              type="button"
              className={styles.lightboxClose}
              onClick={() => dialogRef.current?.close()}
              aria-label="Close enlarged image"
              autoFocus
            >
              <CloseIcon />
            </button>
            {hasMany && (
              <>
                <button
                  type="button"
                  className={`${styles.lightboxNav} ${styles.lightboxPrev}`}
                  onClick={prevPhoto}
                  aria-label="Previous photo"
                >
                  <Chevron dir="left" />
                </button>
                <button
                  type="button"
                  className={`${styles.lightboxNav} ${styles.lightboxNext}`}
                  onClick={nextPhoto}
                  aria-label="Next photo"
                >
                  <Chevron dir="right" />
                </button>
                <p className={styles.lightboxCounter}>
                  {photoIndex + 1} / {images.length}
                </p>
              </>
            )}
          </div>
        ) : null}
      </dialog>
    </>
  );
}
