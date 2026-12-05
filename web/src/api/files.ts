import { request, upload } from "./client";

export interface FileEntry {
  name: string;
  type: "file" | "dir" | "symlink" | "other";
  size: number;
  mode: string;
  mtime: string; // unix nanoseconds as a string (too large for a JS number)
  target?: string;
}

export interface FileContent {
  path: string;
  content: string;
  size: number;
  mtime: string;
  mode: string;
  binary: boolean;
}

export type FileOp = "mkdir" | "rename" | "copy" | "delete" | "chmod" | "extract" | "compress";

export const filesApi = {
  files: (site: number, path: string) =>
    request<{ path: string; entries: FileEntry[]; truncated: boolean }>(
      "GET",
      `/api/v1/sites/${site}/files?path=${encodeURIComponent(path)}`,
    ),
  fileOp: (
    site: number,
    b: { op: FileOp; path?: string; to?: string; paths?: string[]; mode?: string; overwrite?: boolean },
  ) => request<{ count?: number; entry?: FileEntry }>("POST", `/api/v1/sites/${site}/files/op`, b),
  fileContent: (site: number, path: string) =>
    request<FileContent>("GET", `/api/v1/sites/${site}/files/content?path=${encodeURIComponent(path)}`),
  saveFile: (site: number, b: { path: string; content: string; expect_mtime?: string; create?: boolean }) =>
    request<{ entry?: FileEntry }>("PUT", `/api/v1/sites/${site}/files/content`, b),
  fileDownloadURL: (site: number, path: string) =>
    `/api/v1/sites/${site}/files/download?path=${encodeURIComponent(path)}`,
  zipDownloadURL: (site: number, paths: string[]) =>
    `/api/v1/sites/${site}/files/zip?${paths.map((p) => `path=${encodeURIComponent(p)}`).join("&")}`,
  uploadFile: (
    site: number,
    path: string,
    file: Blob,
    overwrite: boolean,
    onProgress?: (f: number) => void,
    signal?: AbortSignal,
  ) =>
    upload<{ entry?: FileEntry }>(
      `/api/v1/sites/${site}/files/upload?path=${encodeURIComponent(path)}${overwrite ? "&overwrite=1" : ""}`,
      file,
      onProgress,
      signal,
    ),
};
