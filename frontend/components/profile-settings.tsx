"use client";

import { useEffect, useRef, useState } from "react";
import { RefreshCw, Upload, ShieldCheck, ShieldOff } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { PasswordHint } from "@/components/password-hint";
import { PasswordInput } from "@/components/password-input";
import { UserAvatar } from "@/components/user-avatar";
import { apiFetch } from "@/lib/api";
import { uploadUserAvatar } from "@/lib/media-upload";
import { useAppDispatch, useAppSelector } from "@/lib/hooks";
import { setMe, updateAvatarUrl, type Me, setMFAEnabled } from "@/lib/features/auth/authSlice";
import { MfaSetupPanel } from "./mfa-setup-panel";

const MAX_AVATAR_BYTES = 2 * 1024 * 1024;
const ALLOWED_AVATAR_TYPES = ["image/jpeg", "image/png", "image/webp"];

// Shared by /profile (customers) and /admin/profile (admins), just like BookingDetail.
export function ProfileSettings() {
  const dispatch = useAppDispatch();
  const me = useAppSelector((state) => state.auth.me);

  // Card 1: Profile picture
  const fileInputRef = useRef<HTMLInputElement>(null);
  const [uploadingAvatar, setUploadingAvatar] = useState(false);
  const [refreshingAvatar, setRefreshingAvatar] = useState(false);
  const [avatarMsg, setAvatarMsg] = useState("");
  const [avatarErr, setAvatarErr] = useState(false);

  // Card 2: Account details
  const [username, setUsername] = useState(me?.username ?? "");
  const [email, setEmail] = useState(me?.email ?? "");
  const [savingProfile, setSavingProfile] = useState(false);
  const [profileMsg, setProfileMsg] = useState("");
  const [profileErr, setProfileErr] = useState(false);
  const [profileMfaCode, setProfileMfaCode] = useState("");
  // to determine needs MFA or no 
  const emailChanged = me !== null && email.trim().toLowerCase() !== me.email.toLowerCase();
  const needsEmailMfa = Boolean(me?.mfa_enabled && emailChanged);
  const profileUnchanged =
    me !== null && username.trim() === me.username && email.trim() === me.email;

  // Sync local inputs if Redux `me` updates (or finishes loading after mount)
  useEffect(() => {
    if (me) {
      setUsername(me.username);
      setEmail(me.email);
    }
  }, [me]);

  // Card 3: Change password
  const [currentPassword, setCurrentPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [savingPassword, setSavingPassword] = useState(false);
  const [passwordMsg, setPasswordMsg] = useState("");
  const [passwordErr, setPasswordErr] = useState(false);
  const [passwordMfaCode, setPasswordMfaCode] = useState("");

  // Card 4 : enable / disable MFA
  const [showMfaSetup, setShowMfaSetup] = useState(false);
  const [showDisableMfa, setShowDisableMfa] = useState(false);
  const [disablePassword, setDisablePassword] = useState("");
  const [disableCode, setDisableCode] = useState("");
  const [disablingMfa, setDisablingMfa] = useState(false);
  const [mfaMsg, setMfaMsg] = useState("");
  const [mfaErr, setMfaErr] = useState(false);

  async function handleAvatarSelect(e: React.ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    e.target.value = ""; // allow re-selecting the same file later
    if (!file || uploadingAvatar) return;

    setAvatarMsg("");
    if (!ALLOWED_AVATAR_TYPES.includes(file.type)) {
      setAvatarErr(true);
      setAvatarMsg("Please choose a JPEG, PNG, or WebP image.");
      return;
    }
    if (file.size > MAX_AVATAR_BYTES) {
      setAvatarErr(true);
      setAvatarMsg("Profile picture must be 2 MB or smaller.");
      return;
    }

    setUploadingAvatar(true);
    try {
      const updated = await uploadUserAvatar(file);
      dispatch(setMe(updated));
      setAvatarErr(false);
      setAvatarMsg("Profile picture updated.");
    } catch (err) {
      setAvatarErr(true);
      setAvatarMsg(err instanceof Error ? err.message : "Could not upload profile picture.");
    } finally {
      setUploadingAvatar(false);
    }
  }

  async function handleRefreshAvatar() {
    if (refreshingAvatar) return;
    setRefreshingAvatar(true);
    setAvatarMsg("");
    try {
      const res = await apiFetch("/api/auth/avatar/resolve");
      if (res.ok) {
        const data: { avatar_url: string; avatar_expires_at: string } = await res.json();
        dispatch(updateAvatarUrl(data));
        setAvatarErr(false);
        setAvatarMsg("Signed photo link refreshed.");
      } else {
        const data = await res.json().catch(() => ({}));
        setAvatarErr(true);
        setAvatarMsg(data.error || "Could not refresh photo.");
      }
    } catch {
      setAvatarErr(true);
      setAvatarMsg("Could not reach the server.");
    } finally {
      setRefreshingAvatar(false);
    }
  }

  async function handleSaveProfile(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (savingProfile) return;

    setSavingProfile(true);
    setProfileMsg("");

    // build request body, email ganti apa ga, kalau ganti butuh mfa totp
    const body: {
      username: string;
      email: string;
      mfa_code?: string;
    } = {
      username: username.trim(),
      email: email.trim(),
    };

    if (needsEmailMfa) {
      body.mfa_code = profileMfaCode.trim();
    }

    try {
      const res = await apiFetch("/api/auth/profile", {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(body),
      });

      if (res.ok) {
        const updated: Me = await res.json();
        // Update Redux immediately so the header ("Hi, {username}") refreshes without a reload
        dispatch(setMe(updated));
        setProfileErr(false);
        setProfileMsg("Profile updated.");
        setProfileMfaCode("")
        return;
      }

      const data = await res.json().catch(() => ({}));
      setProfileMfaCode("")
      setProfileErr(true);
      setProfileMsg(data.error || data.message || "Could not update profile.");
    } catch {
      setProfileErr(true);
      setProfileMsg("Could not reach the server.");
    } finally {
      setSavingProfile(false);
    }
  }

  async function handleChangePassword(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (savingPassword) return;

    setPasswordMsg("");

    if (newPassword !== confirmPassword) {
      setPasswordErr(true);
      setPasswordMsg("New passwords do not match.");
      return;
    }

    const body: {
      current_password: string;
      new_password: string;
      mfa_code?: string;
    } = {
      current_password: currentPassword,
      new_password: newPassword,
    };

    if (me?.mfa_enabled) {
      body.mfa_code = passwordMfaCode.trim();
    }

    setSavingPassword(true);
    try {
      const res = await apiFetch("/api/auth/password", {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(body),
      });

      if (res.ok) {
        setCurrentPassword("");
        setNewPassword("");
        setConfirmPassword("");
        setPasswordErr(false);
        setPasswordMsg("Password updated.");
        setPasswordMfaCode("")
        return;
      }

      const data = await res.json().catch(() => ({}));
      setPasswordMfaCode("")
      setPasswordErr(true);
      setPasswordMsg(data.error || data.message || "Could not update password.");
    } catch {
      setPasswordErr(true);
      setPasswordMsg("Could not reach the server.");
    } finally {
      setSavingPassword(false);
    }
  }

  async function handleDisableMfa(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();

    if (disablingMfa) return;

    setDisablingMfa(true);
    setMfaMsg("");

    try {
      const res = await apiFetch("/api/auth/mfa/disable", {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
        },
        body: JSON.stringify({
          current_password: disablePassword,
          code: disableCode.trim(),
        }),
      });

      if (res.ok) {
        dispatch(setMFAEnabled(false));

        setShowDisableMfa(false);
        setDisablePassword("");
        setDisableCode("");

        setMfaErr(false);
        setMfaMsg("Two-factor authentication has been disabled.");
        return;
      }

      const data = await res.json().catch(() => ({}));

      setMfaErr(true);
      setMfaMsg(data.error || data.message || "Could not disable two-factor authentication.");
      setDisableCode("");
    } catch {
      setMfaErr(true);
      setMfaMsg("Could not reach the server.");
      setDisableCode("");
    } finally {
      setDisablingMfa(false);
    }
  }

  return (
    <div className="max-w-xl space-y-6">
      <div>
        <h1 className="text-2xl font-semibold">Profile settings</h1>
        <p className="text-sm text-muted-foreground">
          Update your profile picture, account details, or password.
        </p>
      </div>

      {/* Card 1: Profile picture (stored in private GCS bucket) */}
      <Card>
        <CardHeader>
          <CardTitle>Profile picture</CardTitle>
          <CardDescription>
            JPEG, PNG, or WebP up to 2 MB. Stored privately and served via expiring signed URLs.
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="flex flex-wrap items-center gap-4">
            <UserAvatar
              username={me?.username ?? ""}
              avatarUrl={me?.avatar_url}
              size="lg"
            />
            <div className="flex flex-wrap items-center gap-2">
              <input
                ref={fileInputRef}
                type="file"
                accept="image/jpeg,image/png,image/webp"
                onChange={handleAvatarSelect}
                className="hidden"
              />
              <Button
                type="button"
                variant="outline"
                disabled={uploadingAvatar}
                onClick={() => fileInputRef.current?.click()}
              >
                <Upload className="size-4" />
                {uploadingAvatar ? "Uploading..." : "Change photo"}
              </Button>
              {me?.avatar_url && (
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  disabled={refreshingAvatar}
                  onClick={handleRefreshAvatar}
                >
                  <RefreshCw className={`size-3.5 ${refreshingAvatar ? "animate-spin" : ""}`} />
                  {refreshingAvatar ? "Refreshing..." : "Refresh link"}
                </Button>
              )}
            </div>
          </div>

          {avatarMsg && (
            <p
              className={
                avatarErr
                  ? "rounded-md border border-destructive/50 bg-destructive/10 p-3 text-sm text-destructive"
                  : "rounded-md border border-green-200 bg-green-50 p-3 text-sm text-green-800 dark:border-green-900 dark:bg-green-950 dark:text-green-300"
              }
            >
              {avatarMsg}
            </p>
          )}
        </CardContent>
      </Card>

      {/* Card 2: Account details */}
      <Card>
        <CardHeader>
          <CardTitle>Account details</CardTitle>
          <CardDescription>
            Both username and email are unique and can be used to log in.
          </CardDescription>
        </CardHeader>
        <form onSubmit={handleSaveProfile}>
          <CardContent className="space-y-4">
            <div className="space-y-2">
              <Label htmlFor="profile-username">Username</Label>
              <Input
                id="profile-username"
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                minLength={3}
                maxLength={30}
                required
              />
            </div>

            <div className="space-y-2">
              <Label htmlFor="profile-email">Email</Label>
              <Input
                id="profile-email"
                type="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                required
              />
            </div>

            {needsEmailMfa && (
              <div className="space-y-2">
                <Label htmlFor="profile-mfa-code">
                  6-digit authenticator code (required to change email)
                </Label>

                <Input
                  id="profile-mfa-code"
                  type="text"
                  inputMode="numeric"
                  autoComplete="one-time-code"
                  placeholder="123456"
                  maxLength={6}
                  value={profileMfaCode}
                  onChange={(e) =>
                    setProfileMfaCode(e.target.value.replace(/\D/g, ""))
                  }
                  className="text-center font-mono tracking-[0.35em]"
                  required
                />
              </div>
            )}

            {profileMsg && (
              <p
                className={
                  profileErr
                    ? "rounded-md border border-destructive/50 bg-destructive/10 p-3 text-sm text-destructive"
                    : "rounded-md border border-green-200 bg-green-50 p-3 text-sm text-green-800 dark:border-green-900 dark:bg-green-950 dark:text-green-300"
                }
              >
                {profileMsg}
              </p>
            )}
          </CardContent>

          <CardFooter className="mt-6 justify-end">
            <Button
              type="submit"
              disabled={
                savingProfile ||
                username.trim() === "" ||
                email.trim() === "" ||
                profileUnchanged ||
                (needsEmailMfa && profileMfaCode.trim().length !== 6)
              }
            >
              {savingProfile ? "Saving..." : "Save changes"}
            </Button>
          </CardFooter>
        </form>
      </Card>

      {/* Card 3: Change password */}
      <Card>
        <CardHeader>
          <CardTitle>Change password</CardTitle>
          <CardDescription>
            Enter your current password before choosing a new one.
          </CardDescription>
        </CardHeader>
        <form onSubmit={handleChangePassword}>
          <CardContent className="space-y-4">
            <div className="space-y-2">
              <Label htmlFor="current-password">Current password</Label>
              <PasswordInput
                id="current-password"
                value={currentPassword}
                onChange={(e) => setCurrentPassword(e.target.value)}
                required
              />
            </div>

            <div className="space-y-2">
              <Label htmlFor="new-password">New password</Label>
              <PasswordInput
                id="new-password"
                minLength={15}
                maxLength={128}
                value={newPassword}
                onChange={(e) => setNewPassword(e.target.value)}
                required
              />
              <PasswordHint password={newPassword} userInputs={[me?.username ?? "", me?.email ?? ""]} />
            </div>

            <div className="space-y-2">
              <Label htmlFor="confirm-password">Confirm new password</Label>
              <PasswordInput
                id="confirm-password"
                minLength={15}
                maxLength={128}
                value={confirmPassword}
                onChange={(e) => setConfirmPassword(e.target.value)}
                required
              />
            </div>

            {me?.mfa_enabled && (
              <div className="space-y-2">
                <Label htmlFor="password-mfa-code">
                  6-digit authenticator code (required to change password)
                </Label>

                <Input
                  id="password-mfa-code"
                  type="text"
                  inputMode="numeric"
                  autoComplete="one-time-code"
                  placeholder="123456"
                  maxLength={6}
                  value={passwordMfaCode}
                  onChange={(e) =>
                    setPasswordMfaCode(e.target.value.replace(/\D/g, ""))
                  }
                  className="text-center font-mono tracking-[0.35em]"
                  required
                />
              </div>
            )}

            {passwordMsg && (
              <p
                className={
                  passwordErr
                    ? "rounded-md border border-destructive/50 bg-destructive/10 p-3 text-sm text-destructive"
                    : "rounded-md border border-green-200 bg-green-50 p-3 text-sm text-green-800 dark:border-green-900 dark:bg-green-950 dark:text-green-300"
                }
              >
                {passwordMsg}
              </p>
            )}
          </CardContent>

          <CardFooter className="mt-6 justify-end">
            <Button
              type="submit"
              disabled={
                savingPassword ||
                currentPassword === "" ||
                newPassword === "" ||
                confirmPassword === "" ||
                (Boolean(me?.mfa_enabled) && passwordMfaCode.trim().length !== 6)
              }
            >
              {savingPassword ? "Updating..." : "Update password"}
            </Button>
          </CardFooter>
        </form>
      </Card>

      {/* Card 4: Two-Factor Authentication */}
      <Card>
        <CardHeader>
          <CardTitle>Two-factor authentication</CardTitle>
          <CardDescription>
            Protect your account with an authenticator app (Google Authenticator or Microsoft Authenticator).
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex items-center gap-2 text-sm font-medium">
              {me?.mfa_enabled ? (
                <>
                  <ShieldCheck className="size-4 text-green-600 dark:text-green-400" />
                  <span>Enabled (Authenticator App)</span>
                </>
              ) : (
                <>
                  <ShieldOff className="size-4 text-muted-foreground" />
                  <span className="text-muted-foreground">Not enabled</span>
                </>
              )}
            </div>

            {!me?.mfa_enabled && !showMfaSetup && (
              <Button type="button" variant="outline" onClick={() => { setShowMfaSetup(true); setMfaMsg(""); }}>
                Enable MFA
              </Button>
            )}

            {me?.mfa_enabled && !showDisableMfa && (
              <Button type="button" variant="outline" onClick={() => { setShowDisableMfa(true); setMfaMsg(""); }}>
                Disable MFA
              </Button>
            )}
          </div>

          {/* kalau mfa disabled dan user pilih Enable MFA */}
          {!me?.mfa_enabled && showMfaSetup && (
            <MfaSetupPanel
              onComplete={() => {
                dispatch(setMFAEnabled(true));
                setShowMfaSetup(false);
                setMfaErr(false);
                setMfaMsg("Two-factor authentication is now enabled.");
              }}
              onCancel={() => {
                setShowMfaSetup(false);
              }}
            />
          )}

          {/* kalau MFA enabled dan user pilih disable MFA*/}
          {me?.mfa_enabled && showDisableMfa && (
            <form onSubmit={handleDisableMfa}>
              <div className="space-y-4">

                {/* Password */}
                <div className="space-y-2">
                  <Label htmlFor="disable-password">
                    Current Password
                  </Label>

                  <PasswordInput
                    id="disable-password"
                    value={disablePassword}
                    onChange={(e) => setDisablePassword(e.target.value)}
                    required
                  />
                </div>

                {/* OTP */}
                <div className="space-y-2">
                  <Label htmlFor="disable-code">
                    6-digit authenticator code
                  </Label>

                  <Input
                    id="disable-code"
                    type="text"
                    inputMode="numeric"
                    autoComplete="one-time-code"
                    placeholder="123456"
                    maxLength={6}
                    value={disableCode}
                    onChange={(e) =>
                      setDisableCode(e.target.value.replace(/\D/g, ""))
                    }
                    className="text-center font-mono tracking-[0.35em]"
                    required
                  />
                </div>

                <div className="flex gap-2">
                  <Button
                    type="submit"
                    variant="destructive"
                    disabled={disablingMfa || disablePassword === "" || disableCode.trim().length !== 6}
                  >
                    {disablingMfa ? "Disabling..." : "Confirm disable"}
                  </Button>

                  <Button
                    type="button"
                    variant="outline"
                    onClick={() => {
                      setShowDisableMfa(false);
                      setDisablePassword("");
                      setDisableCode("");
                      setMfaMsg("");
                    }}
                  >
                    Cancel
                  </Button>
                </div>
              </div>
            </form>
          )}

          {mfaMsg && (
            <p
              className={
                mfaErr
                  ? "rounded-md border border-destructive/50 bg-destructive/10 p-3 text-sm text-destructive"
                  : "rounded-md border border-green-200 bg-green-50 p-3 text-sm text-green-800 dark:border-green-900 dark:bg-green-950 dark:text-green-300"
              }
            >
              {mfaMsg}
            </p>
          )}
        </CardContent>
      </Card>
    </div >
  );
}
