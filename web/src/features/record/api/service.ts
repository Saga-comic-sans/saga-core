import { client } from "@/shared/api/client";
import type { NewComment, ShareRequest } from "../types";

// The ONLY file of this feature that calls the API client (guides/frontend/data-layer.md).
// The client's error middleware throws ApiError on non-2xx, so `data` is set on return.
const path = (id: string) => ({ params: { path: { id } } });

export const recordService = {
  patient: async (id: string) => (await client.GET("/patients/{id}", path(id))).data!,
  save: async (id: string, html: string, baseVersion: number) => (await client.PUT("/patients/{id}/record", { ...path(id), body: { html, baseVersion } })).data!,
  sign: async (id: string) => (await client.POST("/patients/{id}/record/sign", path(id))).data!,
  restore: async (id: string, versionId: string) =>
    (await client.POST("/patients/{id}/record/versions/{versionId}/restore", { params: { path: { id, versionId } } })).data!,

  addComment: async (id: string, body: NewComment) => (await client.POST("/patients/{id}/comments", { ...path(id), body })).data!,
  resolveComment: async (id: string, commentId: string, resolved: boolean) =>
    (await client.PATCH("/patients/{id}/comments/{commentId}", { params: { path: { id, commentId } }, body: { resolved } })).data!,

  files: async (id: string) => (await client.GET("/patients/{id}/files", path(id))).data!,
  upload: async (id: string, file: File) => {
    const form = new FormData();
    form.append("file", file);
    // The typed body only names the part; the serializer sends the bytes as multipart/form-data.
    return (await client.POST("/patients/{id}/files", { ...path(id), body: { file: file.name }, bodySerializer: () => form })).data!;
  },

  share: async (id: string, body: ShareRequest) => (await client.POST("/patients/{id}/shares", { ...path(id), body })).data!,

  staff: async () => (await client.GET("/staff")).data!,
  hospitals: async () => (await client.GET("/hospitals")).data!,
};
