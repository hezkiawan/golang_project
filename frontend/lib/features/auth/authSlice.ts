import { createSlice, type PayloadAction } from "@reduxjs/toolkit";

// same shape as GET /auth/me
export type Me = {
    user_id: number;
    username: string;
    email: string;
    role: string;
    avatar_url?: string;
    avatar_expires_at?: string;
    mfa_enabled?: boolean;
};

type AuthState = {
    me: Me | null; // null = not known yet or logged out
};

const initialState: AuthState = {
    me: null,
};

const authSlice = createSlice({
    name: "auth",
    initialState,
    reducers: {
        setMe(state, action: PayloadAction<Me>) {
            state.me = action.payload;
        },
        updateAvatarUrl(state, action: PayloadAction<{ avatar_url: string; avatar_expires_at: string }>) {
            if (state.me) {
                state.me.avatar_url = action.payload.avatar_url;
                state.me.avatar_expires_at = action.payload.avatar_expires_at;
            }
        },
        setMFAEnabled(state, action: PayloadAction<boolean>) {
            if (state.me) {
                state.me.mfa_enabled = action.payload
            }
        },
        clearMe(state) {
            state.me = null;
        },
    },
});

export const { setMe, updateAvatarUrl, setMFAEnabled, clearMe } = authSlice.actions;
export default authSlice.reducer;
