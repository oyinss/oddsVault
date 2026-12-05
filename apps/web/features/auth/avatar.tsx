"use client";

import { useRef, useState } from "react";
import { faCamera, faTrashCan } from "@fortawesome/free-solid-svg-icons";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";

import { avatarUrl, removeAvatar, uploadAvatar, type AuthUser } from "@/lib/auth";

// A square photo, or the initial when there is none. Plain img: the URL is
// same-origin through the Pages proxy and already sized by the uploader.
export function Avatar({
  username,
  displayName,
  updatedAt,
  className = "size-12 text-lg",
}: {
  username: string;
  displayName: string;
  updatedAt: string | null | undefined;
  className?: string;
}) {
  const src = avatarUrl(username, updatedAt);
  if (src) {
    return (
      // eslint-disable-next-line @next/next/no-img-element
      <img
        src={src}
        alt={`${displayName} profile photo`}
        className={`${className} shrink-0 rounded-xl border border-turf-400/40 object-cover`}
      />
    );
  }
  return (
    <span
      aria-hidden
      className={`${className} grid shrink-0 place-items-center rounded-xl border border-turf-400/40 bg-turf-500/10 font-mono font-bold text-turf-300 uppercase`}
    >
      {displayName.slice(0, 1)}
    </span>
  );
}

// The uploader crops to a square and shrinks to 256px in the browser, so the
// API only ever sees a small JPEG.
async function squareJpeg(file: File): Promise<Blob> {
  const bitmap = await createImageBitmap(file);
  const side = Math.min(bitmap.width, bitmap.height);
  const sx = (bitmap.width - side) / 2;
  const sy = (bitmap.height - side) / 2;
  const canvas = document.createElement("canvas");
  canvas.width = 256;
  canvas.height = 256;
  const context = canvas.getContext("2d");
  if (!context) throw new Error("This browser cannot resize the image.");
  context.drawImage(bitmap, sx, sy, side, side, 0, 0, 256, 256);
  bitmap.close?.();
  const blob = await new Promise<Blob | null>((resolve) =>
    canvas.toBlob(resolve, "image/jpeg", 0.86),
  );
  if (!blob) throw new Error("Could not read that image.");
  return blob;
}

export function AvatarUploader({
  user,
  onUpdated,
  size = "size-12 text-lg",
}: {
  user: AuthUser;
  onUpdated: () => void;
  size?: string;
}) {
  const input = useRef<HTMLInputElement>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function choose(event: React.ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0];
    event.target.value = "";
    if (!file) return;
    setBusy(true);
    setError(null);
    try {
      const blob = await squareJpeg(file);
      await uploadAvatar(blob);
      onUpdated();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not upload the photo.");
    } finally {
      setBusy(false);
    }
  }

  async function clear() {
    setBusy(true);
    setError(null);
    try {
      await removeAvatar();
      onUpdated();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not remove the photo.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="flex flex-col items-start gap-1">
      <div className="relative">
        <Avatar
          username={user.username}
          displayName={user.display_name}
          updatedAt={user.avatar_updated_at}
          className={size}
        />
        <button
          type="button"
          onClick={() => input.current?.click()}
          disabled={busy}
          title={user.avatar_updated_at ? "Change photo" : "Upload photo"}
          aria-label={user.avatar_updated_at ? "Change photo" : "Upload photo"}
          className="absolute -bottom-1 -right-1 grid size-5 place-items-center rounded-full border border-line bg-ink-900 text-mist-300 transition hover:text-turf-300 disabled:opacity-60"
        >
          <FontAwesomeIcon icon={faCamera} className="size-2.5" />
        </button>
        <input
          ref={input}
          type="file"
          accept="image/png,image/jpeg,image/webp"
          className="hidden"
          onChange={(event) => void choose(event)}
        />
      </div>
      <div className="flex items-center gap-2">
        <button
          type="button"
          onClick={() => input.current?.click()}
          disabled={busy}
          className="font-mono text-[9px] tracking-widest text-mist-500 uppercase hover:text-mist-200 disabled:opacity-60"
        >
          {busy ? "uploading" : user.avatar_updated_at ? "change photo" : "add photo"}
        </button>
        {user.avatar_updated_at ? (
          <button
            type="button"
            onClick={() => void clear()}
            disabled={busy}
            title="Remove photo"
            aria-label="Remove photo"
            className="text-mist-600 hover:text-loss-300 disabled:opacity-60"
          >
            <FontAwesomeIcon icon={faTrashCan} className="size-2.5" />
          </button>
        ) : null}
      </div>
      {error ? <p className="text-[10px] text-flag-400">{error}</p> : null}
    </div>
  );
}
