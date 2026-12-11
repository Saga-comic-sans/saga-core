/** Same rule as the node (identity.MinPasswordLen); the node has the last word. */
export const MIN_PASSWORD = 12;

// GET /departments needs a session and the person joining has none yet, so the join form lists
// the departments the node seeds (backend/internal/node/seed/identity.go). An unknown id gets a 422.
// ponytail: static list; serve departments publicly if hospitals start adding their own.
export const JOIN_DEPARTMENTS = [
  { id: "cardiology", name: "Cardiology" },
  { id: "emergency", name: "Emergency" },
  { id: "icu", name: "Intensive care" },
  { id: "pediatrics", name: "Pediatrics" },
  { id: "maternity", name: "Maternity" },
  { id: "surgery", name: "Surgery" },
  { id: "oncology", name: "Oncology" },
];
