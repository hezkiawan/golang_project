"use client";

import { useEffect, useRef, useState } from "react";
import { apiFetch } from "@/lib/api";
import { useAppDispatch } from "@/lib/hooks";
import { updateAvatarUrl } from "@/lib/features/auth/authSlice";
import { cn } from "@/lib/utils";

type UserAvatarProps = {
  username: string;
  avatarUrl?: string;
  size?: "sm" | "lg";
  className?: string;
};

// Displays the logged-in user's private GCS avatar with initials fallback
// and automatic one-shot refresh if the signed URL expires.
export function UserAvatar({ username, avatarUrl, size = "sm", className }: UserAvatarProps) {
  const dispatch = useAppDispatch();
  const [failed, setFailed] = useState(false);
  const retriedRef = useRef(false);

  useEffect(() => {
    setFailed(false);
  }, [avatarUrl]);

  async function handleError() {
    if (retriedRef.current) {
      setFailed(true);
      return;
    }
    retriedRef.current = true;
    try {
      const res = await apiFetch("/api/auth/avatar/resolve");
      if (res.ok) {
        const data: { avatar_url: string; avatar_expires_at: string } = await res.json();
        dispatch(updateAvatarUrl(data));
        return;
      }
    } catch {
      // fall through to initials fallback
    }
    setFailed(true);
  }

  function handleLoad() {
    retriedRef.current = false;
    setFailed(false);
  }

  const sizeClass = size === "lg" ? "size-16 text-xl" : "size-8 text-xs";
  const initial = (username.trim()[0] ?? "?").toUpperCase();

  if (!avatarUrl || failed) {
    return (
      <span
        className={cn(
          "inline-flex shrink-0 items-center justify-center rounded-full bg-primary/15 font-semibold text-primary",
          sizeClass,
          className,
        )}
        aria-hidden="true"
      >
        {initial}
      </span>
    );
  }

  return (
    <img
      src={avatarUrl}
      alt={`${username} avatar`}
      onError={handleError}
      onLoad={handleLoad}
      className={cn("shrink-0 rounded-full border object-cover", sizeClass, className)}
    />
  );
}
