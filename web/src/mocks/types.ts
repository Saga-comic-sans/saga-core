/* Domain model shared by the mock database, the API layer and the UI.
   Shapes follow the node API contracts planned in docs/architecture.md. */

export type DepartmentId = "cardiology" | "emergency" | "icu" | "pediatrics" | "maternity" | "surgery" | "oncology";

export interface Department {
  id: DepartmentId;
  name: string;
  head: string;
  beds: number;
  floor: string;
}

export type NodeStatus = "local" | "online" | "syncing" | "offline";

export interface Hospital {
  id: string;
  node: string;
  name: string;
  city: string;
  wilaya: string;
  lat: number;
  lng: number;
  status: NodeStatus;
  latencyMs?: number;
  lastSyncMin: number;
  syncProgress?: number;
  beds: { free: number; total: number };
  oNegUnits: number;
  ventilators: number;
  sharedResources: number;
  sharedWorkflows: number;
  departments: number;
}

export type StaffRole = "Attending physician" | "Resident" | "Head nurse" | "Nurse" | "Head of blood bank" | "Biomedical engineer" | "Pharmacist" | "Administrator";

export interface Staff {
  id: string;
  name: string;
  role: StaffRole;
  departmentId: DepartmentId;
  email: string;
  phone: string;
  shift: "on-shift" | "on-call" | "off";
  admin?: boolean;
  lastActiveMin: number;
}

export type PatientStatus = "admitted" | "critical" | "observation" | "outpatient" | "discharged" | "transfer";

export interface Vital {
  label: string;
  value: string;
  unit: string;
  range: string;
  state: "normal" | "watch" | "critical";
}

export interface Medication {
  name: string;
  dose: string;
  frequency: string;
  prescribedBy: string;
  since: string;
}

export interface RecordEvent {
  id: string;
  at: string;
  actor: string;
  kind: "edit" | "lab" | "share" | "sync" | "admit" | "comment" | "transfer";
  text: string;
  meta?: string;
}

export interface RecordComment {
  id: string;
  author: string;
  at: string;
  body: string;
  section: string;
  replies: { id: string; author: string; at: string; body: string }[];
}

export interface RecordVersion {
  id: string;
  label: string;
  at: string;
  author: string;
  summary: string;
}

export type CustomValue = string | number | boolean | null;

export interface Patient {
  id: string;
  mrn: string;
  firstName: string;
  lastName: string;
  sex: "F" | "M";
  dob: string;
  bloodType: string;
  departmentId: DepartmentId;
  ward: string;
  bed: string | null;
  attendingId: string;
  status: PatientStatus;
  allergies: string[];
  cnas: string;
  phone: string;
  wilaya: string;
  admittedAt: string;
  reason: string;
  diagnosis: { code: string; label: string };
  custom: Record<string, CustomValue>;
  vitals: Vital[];
  medications: Medication[];
  recordHtml: string;
  events: RecordEvent[];
  comments: RecordComment[];
  versions: RecordVersion[];
  sharedWith: string[];
  updatedAt: string;
}

export type ColumnType = "text" | "number" | "date" | "select" | "person" | "file" | "checkbox";

export interface Column {
  id: string;
  label: string;
  type: ColumnType;
  builtIn: boolean;
  visible: boolean;
  required?: boolean;
  shared?: boolean;
  format?: string;
  options?: string[];
}

export type ResourceType = "bed" | "equipment" | "blood" | "pharmacy";
export type ResourceStatus = "available" | "in-use" | "maintenance" | "reserved" | "low" | "ready" | "on-loan";

export interface Resource {
  id: string;
  code: string;
  name: string;
  sub: string;
  type: ResourceType;
  group: string;
  location: string;
  status: ResourceStatus;
  level: number;
  levelLabel: string;
  quantity?: number;
  threshold?: number;
  shared: boolean;
  departmentId: DepartmentId;
  updatedAt: string;
  loanedTo?: string;
}

export type Danger = "low" | "medium" | "high" | "critical";

export interface WorkflowField {
  id: string;
  label: string;
  type: "text" | "number" | "select" | "date";
  required: boolean;
  options?: string[];
}

export interface FlowNode {
  id: string;
  kind: "trigger" | "executors" | "data" | "resource" | "targets" | "danger" | "approval" | "notify" | "response";
  x: number;
  y: number;
}

export interface Workflow {
  id: string;
  code: string;
  title: string;
  description: string;
  danger: Danger;
  resource: string;
  resourceType: ResourceType | "records" | "staff";
  targets: "all" | string[];
  nearestFirst: boolean;
  maxResponders: number;
  roles: string[];
  fields: WorkflowField[];
  responseMinutes: number;
  escalate: boolean;
  escalateTo: string;
  notifySms: boolean;
  banner: boolean;
  status: "active" | "draft" | "archived";
  definedBy: string;
  updatedAt: string;
  runs: number;
  version: number;
  nodes: FlowNode[];
}

export type RequestStatus = "pending" | "accepted" | "declined" | "fulfilled" | "expired";

export interface NetworkRequest {
  id: string;
  workflowId: string;
  title: string;
  detail: string;
  danger: Danger;
  direction: "incoming" | "outgoing";
  fromHospitalId: string;
  toHospitalIds: string[];
  status: RequestStatus;
  createdAt: string;
  dueAt: string;
  values: Record<string, string>;
  responder?: string;
  respondedAt?: string;
}

export interface Notification {
  id: string;
  kind: "request" | "alert" | "record" | "sync" | "system";
  title: string;
  body: string;
  at: string;
  read: boolean;
  href?: string;
}

export interface AuditEntry {
  id: string;
  actor: string;
  action: string;
  target: string;
  at: string;
  node: string;
}

export interface CurrentUser extends Staff {
  title: string;
  locale: "en" | "fr" | "ar";
}

export interface AssistantSource {
  kind: "patient" | "resource" | "hospital" | "request";
  id: string;
  label: string;
  sub: string;
}

export interface AssistantMessage {
  id: string;
  role: "user" | "assistant";
  text: string;
  at: string;
  sources?: AssistantSource[];
}

export interface AssistantThread {
  id: string;
  title: string;
  createdAt: string;
  updatedAt: string;
  patientId?: string;
  messages: AssistantMessage[];
}
