export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
  ) {
    super(message);
  }
}

let csrfToken = "";
export function setCsrfToken(t: string) {
  csrfToken = t;
}

/**
 * upload sends a file as a raw body with progress reports (fetch cannot
 * report upload progress). Resolves with the parsed JSON response.
 */
export function upload<T>(
  path: string,
  file: Blob,
  onProgress?: (fraction: number) => void,
  signal?: AbortSignal,
): Promise<T> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open("POST", path);
    xhr.setRequestHeader("Content-Type", "application/octet-stream");
    xhr.setRequestHeader("Accept", "application/json");
    if (csrfToken) xhr.setRequestHeader("X-CSRF-Token", csrfToken);
    xhr.upload.onprogress = (e) => e.lengthComputable && onProgress?.(e.loaded / e.total);
    xhr.onerror = () =>
      reject(new ApiError(0, "network", "The upload was interrupted. Check your connection and try again."));
    xhr.onabort = () => reject(new ApiError(0, "aborted", "Upload cancelled."));
    xhr.onload = () => {
      let data: unknown = null;
      try {
        data = xhr.responseText ? JSON.parse(xhr.responseText) : null;
      } catch {
        // not JSON
      }
      if (xhr.status >= 200 && xhr.status < 300) {
        resolve(data as T);
        return;
      }
      const err = (data as { error?: { code?: string; message?: string } } | null)?.error;
      const apiErr = new ApiError(
        xhr.status,
        err?.code ?? "http_error",
        err?.message ?? `Upload failed (${xhr.status})`,
      );
      if (xhr.status === 401 && apiErr.code === "unauthenticated") onUnauthenticated();
      reject(apiErr);
    };
    signal?.addEventListener("abort", () => xhr.abort());
    xhr.send(file);
  });
}

// Called when the server says the session is gone, so the app can show sign-in.
let onUnauthenticated: () => void = () => {};
export function setUnauthenticatedHandler(fn: () => void) {
  onUnauthenticated = fn;
}

/**
 * Sensitive actions answer "confirm_required" when the password was last
 * entered more than a few minutes ago. The app registers a handler that asks
 * for it; the request is then sent again once.
 */
let confirmHandler: (() => Promise<boolean>) | null = null;
let pendingConfirm: Promise<boolean> | null = null;
export function setConfirmHandler(fn: (() => Promise<boolean>) | null) {
  confirmHandler = fn;
}

async function withConfirm<T>(fn: () => Promise<T>): Promise<T> {
  try {
    return await fn();
  } catch (e) {
    if (!(e instanceof ApiError && e.code === "confirm_required" && confirmHandler)) throw e;
    // Several requests may need it at once: ask only once.
    pendingConfirm ??= confirmHandler().finally(() => {
      pendingConfirm = null;
    });
    if (!(await pendingConfirm)) throw e;
    return fn();
  }
}

export function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  return withConfirm(() => send<T>(method, path, body));
}

/** saveDownload fetches a file (asking for the password if needed) and saves it. */
export async function saveDownload(path: string, fallbackName: string): Promise<undefined> {
  const res = await withConfirm(async () => {
    const r = await fetch(path, { credentials: "same-origin" });
    if (!r.ok) {
      let err: { code?: string; message?: string } | undefined;
      try {
        err = ((await r.json()) as { error?: { code?: string; message?: string } }).error;
      } catch {
        // not JSON
      }
      if (r.status === 401 && err?.code === "unauthenticated") onUnauthenticated();
      throw new ApiError(r.status, err?.code ?? "http_error", err?.message ?? `Download failed (${r.status})`);
    }
    return r;
  });
  const name = /filename="([^"]+)"/.exec(res.headers.get("Content-Disposition") ?? "")?.[1] ?? fallbackName;
  const url = URL.createObjectURL(await res.blob());
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 30_000);
}

export async function send<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = { Accept: "application/json" };
  if (body !== undefined) headers["Content-Type"] = "application/json";
  if (method !== "GET" && csrfToken) headers["X-CSRF-Token"] = csrfToken;
  const res = await fetch(path, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
    credentials: "same-origin",
  });
  if (res.status === 204) return undefined as T;
  let data: unknown = null;
  try {
    data = await res.json();
  } catch {
    // empty or non-JSON body
  }
  if (!res.ok) {
    const err = (data as { error?: { code?: string; message?: string } } | null)?.error;
    const apiErr = new ApiError(
      res.status,
      err?.code ?? "http_error",
      err?.message ?? `Request failed (${res.status})`,
    );
    if (res.status === 401 && apiErr.code === "unauthenticated") onUnauthenticated();
    throw apiErr;
  }
  const maybe = data as { csrf_token?: string } | null;
  if (maybe?.csrf_token) csrfToken = maybe.csrf_token;
  return data as T;
}

export function errorMessage(e: unknown): string {
  return e instanceof Error ? e.message : "Something went wrong.";
}
