/**
 * Calls the backend. Rivet always has one: the desktop window, or the
 * same Go backend in server mode (`go run -tags server .`) for working on
 * the interface in a browser.
 */
export async function callBackend<Result>(call: () => Promise<Result>): Promise<Result> {
  return call();
}
