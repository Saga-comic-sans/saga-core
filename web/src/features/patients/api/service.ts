import { client } from "@/shared/api/client";
import type { ColumnPatch, NewColumn, NewPatient, PatientPatch, PatientQuery } from "../types";

// The ONLY file of this feature that calls the API client (guides/frontend/data-layer.md).
// The client's error middleware throws ApiError on non-2xx, so `data` is set on return.
const filters = ({ tab, q, ward, attending }: PatientQuery) => ({ tab, q, ward, attending });

export const patientsService = {
  list: async (query: PatientQuery) => {
    const { dept, page, pageSize, sort, dir } = query;
    return (await client.GET("/departments/{dept}/patients", { params: { path: { dept }, query: { ...filters(query), page, pageSize, sort, dir } } })).data!;
  },
  /** The CSV of the current filters (all pages), as the node renders it. */
  exportCsv: async (query: PatientQuery) =>
    (await client.GET("/departments/{dept}/patients.csv", { params: { path: { dept: query.dept }, query: filters(query) }, parseAs: "blob" })).data!,
  create: async (body: NewPatient) => (await client.POST("/patients", { body })).data!,
  import: async (body: NewPatient[]) => (await client.POST("/patients/import", { body })).data!,
  update: async (id: string, version: number, body: PatientPatch) =>
    (await client.PATCH("/patients/{id}", { params: { path: { id }, header: { "If-Match": version } }, body })).data!,

  columns: async (dept: string) => (await client.GET("/departments/{dept}/columns", { params: { path: { dept } } })).data!,
  addColumn: async (dept: string, body: NewColumn) => (await client.POST("/departments/{dept}/columns", { params: { path: { dept } }, body })).data!,
  updateColumn: async (dept: string, key: string, body: ColumnPatch) =>
    (await client.PATCH("/departments/{dept}/columns/{key}", { params: { path: { dept, key } }, body })).data!,
  removeColumn: async (dept: string, key: string) => {
    await client.DELETE("/departments/{dept}/columns/{key}", { params: { path: { dept, key } } });
  },

  me: async () => (await client.GET("/me")).data!,
  staff: async () => (await client.GET("/staff")).data!,
};
