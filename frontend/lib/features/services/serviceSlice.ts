import { apiFetch } from "@/lib/api";
import { createAsyncThunk, createSlice, type PayloadAction } from "@reduxjs/toolkit";

export type ServiceMedia = {
    id: number;
    service_id: number;
    object_key: string;
    media_type: "image" | "video";
    content_type: string;
    size_bytes: number;
    url: string;
    expires_at: string;
    created_at: string;
};

export type Service = {
    id: number;
    name: string;
    description: string;
    price: number;
    duration_minutes: number;
    media: ServiceMedia[];
};

export type ServiceInput = {
    name: string;
    description: string;
    price: number;
    duration_minutes: number;
};

type ServicesState = {
    items: Service[];
    loadStatus: "idle" | "loading" | "succeeded" | "failed";
    addStatus: "idle" | "loading" | "failed";
    error: string | null;
};

const initialState: ServicesState = {
    items: [],
    loadStatus: "idle",
    addStatus: "idle",
    error: null,
};

export const fetchServices = createAsyncThunk<Service[], void, { rejectValue: string }>(
    "services/fetchAll",
    async (_, { rejectWithValue }) => {
        const res = await apiFetch("/api/services");
        if (!res.ok) return rejectWithValue("Could not load services");
        return (await res.json()) as Service[];
    },
);

export const addService = createAsyncThunk<Service, ServiceInput, { rejectValue: string }>(
    "services/add",
    async (input, { rejectWithValue }) => {
        const res = await apiFetch("/api/services", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify(input),
        });
        if (!res.ok) {
            const data = await res.json().catch(() => ({}));
            return rejectWithValue(data.error || data.message || "Could not add service");
        }
        return (await res.json()) as Service;
    },
);

export const updateService = createAsyncThunk<Service, { id: number } & ServiceInput, { rejectValue: string }>(
    "services/update",
    async ({ id, name, description, price, duration_minutes }, { rejectWithValue }) => {
        const res = await apiFetch("/api/services/" + id, {
            method: "PUT",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ name, description, price, duration_minutes }),
        });
        if (!res.ok) {
            const data = await res.json().catch(() => ({}));
            return rejectWithValue(data.error || "Could not update the service");
        }
        return (await res.json()) as Service;
    },
);

export const deleteService = createAsyncThunk<number, number, { rejectValue: string }>(
    "services/delete",
    async (id, { rejectWithValue }) => {
        const res = await apiFetch("/api/services/" + id, { method: "DELETE" });
        if (!res.ok) {
            const data = await res.json().catch(() => ({}));
            return rejectWithValue(data.error || "Could not delete the service");
        }
        return id;
    },
);

const servicesSlice = createSlice({
    name: "services",
    initialState,
    reducers: {
        updateServiceMediaUrl(
            state,
            action: PayloadAction<{ serviceId: number; mediaId: number; url: string; expiresAt: string }>,
        ) {
            const { serviceId, mediaId, url, expiresAt } = action.payload;
            const svc = state.items.find((s) => s.id === serviceId);
            const media = svc?.media.find((m) => m.id === mediaId);
            if (media) {
                media.url = url;
                media.expires_at = expiresAt;
            }
        },
    },
    extraReducers: (builder) => {
        builder
            .addCase(fetchServices.pending, (state) => {
                state.loadStatus = "loading";
            })
            .addCase(fetchServices.fulfilled, (state, action) => {
                state.loadStatus = "succeeded";
                state.items = action.payload;
            })
            .addCase(fetchServices.rejected, (state, action) => {
                state.loadStatus = "failed";
                state.error = action.payload ?? "error";
            })
            .addCase(addService.pending, (state) => {
                state.addStatus = "loading";
                state.error = null;
            })
            .addCase(addService.fulfilled, (state, action) => {
                state.addStatus = "idle";
                state.items.push(action.payload);
            })
            .addCase(addService.rejected, (state, action) => {
                state.addStatus = "failed";
                state.error = action.payload ?? "Something went wrong";
            });
    },
});

export const { updateServiceMediaUrl } = servicesSlice.actions;
export default servicesSlice.reducer;
