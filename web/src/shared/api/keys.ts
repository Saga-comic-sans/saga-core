// Query keys for data that more than one feature reads, so they share one cache entry:
// the shell and Settings both show the current user and the departments.
export const sharedKeys = {
  me: ["me"] as const,
  departments: ["departments"] as const,
};
