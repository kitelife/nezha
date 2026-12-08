/** Returns a readable message for an error thrown by a call or the page. */
export function errorMessage(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}
