import type { Landing } from "../types";

// Schema type -> UI type. Identity until the shapes differ.
export const toLanding = (wire: Landing): Landing => wire;
