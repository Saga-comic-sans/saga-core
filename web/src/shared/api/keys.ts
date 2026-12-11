// Query keys for data that more than one feature reads, so they share one cache entry:
// the shell and Settings both show the current user and the departments; Settings, the patient
// list and the record all show staff names and the hospitals of the network.
export const sharedKeys = {
  me: ["me"] as const,
  departments: ["departments"] as const,
  staff: ["staff"] as const,
  // Not ["hospitals"]: the legacy mock pages (network, workflows) still cache their own list there.
  hospitals: ["hospitals", "node"] as const,
};
