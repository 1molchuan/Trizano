// Paths as the node gives them: absolute ones start with "/", a Windows
// drive ("C:/") or "~/" for the home directory, and use forward slashes.

/**
 * A file tab's path names a file outside the workspace when it is absolute
 * or under the home directory as "~/…"; the files pane shows it read-only,
 * apart from the tree. Paths inside the workspace are relative.
 */
export function isExternalPath(path: string): boolean {
  return path.startsWith("/") || path.startsWith("~/") || DRIVE_ROOT.test(path);
}

/** A Windows drive's root as the node writes it, "C:/". */
const DRIVE_ROOT = /^[A-Za-z]:\//;

/**
 * A path as the node gives paths: an agent on Windows writes C:\Users\me\a.go, or
 * c:/Users/me/a.go, which the node calls C:/Users/me/a.go. Other paths stay as they are.
 */
export function slashPath(path: string): string {
  if (!/^[A-Za-z]:[\\/]/.test(path)) return path;
  return path[0]!.toUpperCase() + path.slice(1).replace(/\\/g, "/");
}

/** The directory holding an absolute path: "/" for "/srv", "C:/" for "C:/Users". */
export function parentDir(path: string): string {
  const parent = path.slice(0, path.lastIndexOf("/"));
  if (parent === "") return "/";
  return /^[A-Za-z]:$/.test(parent) ? `${parent}/` : parent;
}
