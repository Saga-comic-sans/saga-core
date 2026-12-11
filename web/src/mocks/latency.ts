/** Simulated network latency for the mock API, so loaders and skeletons are real. */
let slow = false;

export function setSlowNetwork(on: boolean) {
  slow = on;
}

export function delay(min = 280, max = 720) {
  const ms = (slow ? 3 : 1) * (min + Math.random() * (max - min));
  return new Promise<void>((resolve) => setTimeout(resolve, ms));
}
