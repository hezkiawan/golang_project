"use client";

import { useEffect, useRef, useState } from "react";
import { RefreshCw, Upload } from "lucide-react";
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
import { setMe, updateAvatarUrl, type Me } from "@/lib/features/auth/authSlice";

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

  const profileUnchanged =
    me !== null && username.trim() === me.username && email.trim() === me.email;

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
    try {
      const res = await apiFetch("/api/auth/profile", {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ username: username.trim(), email: email.trim() }),
      });

      if (res.ok) {
        const updated: Me = await res.json();
        // Update Redux immediately so the header ("Hi, {username}") refreshes without a reload
        dispatch(setMe(updated));
        setProfileErr(false);
        setProfileMsg("Profile updated.");
        return;
      }

      const data = await res.json().catch(() => ({}));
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

    setSavingPassword(true);
    try {
      const res = await apiFetch("/api/auth/password", {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          current_password: currentPassword,
          new_password: newPassword,
        }),
      });

      if (res.ok) {
        setCurrentPassword("");
        setNewPassword("");
        setConfirmPassword("");
        setPasswordErr(false);
        setPasswordMsg("Password updated.");
        return;
      }

      const data = await res.json().catch(() => ({}));
      setPasswordErr(true);
      setPasswordMsg(data.error || data.message || "Could not update password.");
    } catch {
      setPasswordErr(true);
      setPasswordMsg("Could not reach the server.");
    } finally {
      setSavingPassword(false);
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
                profileUnchanged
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
                confirmPassword === ""
              }
            >
              {savingPassword ? "Updating..." : "Update password"}
            </Button>
          </CardFooter>
        </form>
      </Card>
    </div>
  );
}
