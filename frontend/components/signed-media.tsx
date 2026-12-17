"use client";

import { useEffect, useRef, useState } from "react";
import { RefreshCw } from "lucide-react";
import { Button } from "@/components/ui/button";
import { apiFetch } from "@/lib/api";
import { cn } from "@/lib/utils";

type SignedMediaProps = {
  mediaType: "image" | "video";
  initialUrl: string;
  alt: string;
  resolvePath: string; // e.g. "/api/services/4/media/9/resolve"
  className?: string;
  fit?: "cover" | "contain";
  showRefreshButton?: boolean;
  onResolved?: (url: string, expiresAt: string) => void;
};

// Renders a private-bucket image or video from a short-lived GCS Signed URL.
// Automatically refreshes once if the URL expires (onError), and also supports manual refresh.
export function SignedMedia({
  mediaType,
  initialUrl,
  alt,
  resolvePath,
  className,
  fit = "cover",
  showRefreshButton = true,
  onResolved,
}: SignedMediaProps) {
  const [src, setSrc] = useState(initialUrl);
  const [failed, setFailed] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const autoRetriedRef = useRef(false);

  // Reset when parent swaps to a different media item or fresh URL
  useEffect(() => {
    setSrc(initialUrl);
    setFailed(false);
  }, [initialUrl]);

  // reset when different media
  useEffect(() => {
    autoRetriedRef.current = false;
    setFailed(false);
  }, [resolvePath]);

  async function handleRefresh() {
    if (refreshing) return;
    setRefreshing(true);
    try {
      const res = await apiFetch(resolvePath);
      if (res.ok) {
        const data: { url: string; expires_at: string } = await res.json();
        setSrc(data.url);
        setFailed(false);
        onResolved?.(data.url, data.expires_at);
      } else {
        setFailed(true);
      }
    } catch {
      setFailed(true);
    } finally {
      setRefreshing(false);
    }
  }

  function handleMediaError() {
    // First load error (e.g. signed URL expired while tab stayed open): auto-refresh once
    if (!autoRetriedRef.current) {
      autoRetriedRef.current = true;
      void handleRefresh();
      return;
    }
    setFailed(true);
  }

  function handleMediaLoad() {
    autoRetriedRef.current = false;
    setFailed(false);
  }

  return (
    <div className={cn("relative overflow-hidden bg-muted", className)}>
      {failed ? (
        <div className="flex h-full w-full flex-col items-center justify-center gap-2 p-4 text-center">
          <p className="text-xs text-muted-foreground">Media link expired or unavailable.</p>
          <Button type="button" variant="outline" size="sm" onClick={handleRefresh} disabled={refreshing}>
            <RefreshCw className={cn("size-3.5", refreshing && "animate-spin")} />
            {refreshing ? "Refreshing..." : "Refresh media"}
          </Button>
        </div>
      ) : mediaType === "video" ? (
        <video
          key={src}
          src={src}
          controls
          preload="metadata"
          onLoadedMetadata={handleMediaLoad}
          onError={handleMediaError}
          className={cn("h-full w-full", fit === "contain" ? "object-contain bg-black/90" : "object-cover")}
        />
      ) : (
        <img
          src={src}
          alt={alt}
          onLoad={handleMediaLoad}
          onError={handleMediaError}
          className={cn("h-full w-full", fit === "contain" ? "object-contain" : "object-cover")}
        />
      )}

      {showRefreshButton && !failed && (
        <button
          type="button"
          onClick={handleRefresh}
          disabled={refreshing}
          title="Refresh signed media URL"
          aria-label="Refresh signed media URL"
          className="absolute top-2 right-2 flex size-7 items-center justify-center rounded-full bg-background/80 text-foreground shadow-sm backdrop-blur-xs transition-colors hover:bg-background"
        >
          <RefreshCw className={cn("size-3.5", refreshing && "animate-spin")} />
        </button>
      )}
    </div>
  );
}
