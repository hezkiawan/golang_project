"use client";

import { useDeferredValue, useMemo } from "react";
import { ZxcvbnFactory } from "@zxcvbn-ts/core";
import * as zxcvbnCommon from "@zxcvbn-ts/language-common";
import * as zxcvbnEn from "@zxcvbn-ts/language-en";

// Initialize once at module load so dictionaries aren't rebuilt on every keystroke.
const zxcvbn = new ZxcvbnFactory({
  translations: zxcvbnEn.translations,
  graphs: zxcvbnCommon.adjacencyGraphs,
  dictionary: {
    ...zxcvbnCommon.dictionary,
    ...zxcvbnEn.dictionary,
  },
});

const STRENGTH_META = [
  { label: "Very weak", bar: "bg-destructive", text: "text-destructive" },
  { label: "Weak", bar: "bg-destructive", text: "text-destructive" },
  { label: "Fair", bar: "bg-amber-500", text: "text-amber-600 dark:text-amber-400" },
  { label: "Strong", bar: "bg-green-600 dark:bg-green-500", text: "text-green-600 dark:text-green-400" },
  { label: "Very strong", bar: "bg-green-600 dark:bg-green-500", text: "text-green-600 dark:text-green-400" },
] as const;

type PasswordHintProps = {
  password: string;
  // User-specific terms (username, email) so zxcvbn penalizes passwords containing them
  userInputs?: string[];
};

export function PasswordHint({ password, userInputs = [] }: PasswordHintProps) {
  // Defer scoring slightly so typing stays responsive on long inputs
  const deferredPassword = useDeferredValue(password);

  // Array.from counts Unicode characters (mirrors Go's utf8.RuneCountInString)
  const chars = Array.from(password).length;
  const bytes = new TextEncoder().encode(password).length;

  const userInputsKey = userInputs.join("\0");
  const result = useMemo(() => {
    if (deferredPassword === "") return null;
    const inputs = ["homefix", ...userInputs.map((s) => s.trim()).filter(Boolean)];
    return zxcvbn.check(deferredPassword, inputs);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [deferredPassword, userInputsKey]);

  if (chars === 0) {
    return (
      <p className="text-xs text-muted-foreground">
        At least 15 characters. Spaces and any characters are allowed.
      </p>
    );
  }

  if (bytes > 128) {
    return (
      <p className="text-xs text-destructive">
        Password is too long (max 128 bytes).
      </p>
    );
  }

  const score = result?.score ?? 0;
  const meta = STRENGTH_META[score];
  const filledBars = score === 0 ? 1 : score;
  const hint = result?.feedback.warning || result?.feedback.suggestions[0] || "";

  return (
    <div className="space-y-1.5 pt-0.5">
      {/* 4-segment strength meter (zxcvbn scores 0..4; backend requires >= 3) */}
      <div className="grid grid-cols-4 gap-1" aria-hidden="true">
        {[1, 2, 3, 4].map((segment) => (
          <div
            key={segment}
            className={`h-1 rounded-full transition-colors ${
              segment <= filledBars ? meta.bar : "bg-muted"
            }`}
          />
        ))}
      </div>

      <div className="flex items-center justify-between gap-2 text-xs">
        <span className={meta.text}>Strength: {meta.label}</span>
        <span className={chars < 15 ? "text-muted-foreground" : "text-green-600 dark:text-green-400"}>
          {chars < 15 ? `${chars} / 15 characters min` : `${chars} characters`}
        </span>
      </div>

      {hint && <p className="text-xs text-muted-foreground">{hint}</p>}
    </div>
  );
}
