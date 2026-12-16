export interface RunResult {
  code: number;
  stdout: string;
  stderr: string;
}

export interface RunOptions {
  cwd?: string;
  env?: NodeJS.ProcessEnv;
  input?: string;
  timeout?: number;
}

/** Guard finding kinds. New kinds may be added, so keep a fallback branch. */
export type FindingKind =
  | "notes-path"
  | "blocked-path"
  | "managed-path"
  | "fingerprint"
  | "block-word"
  | (string & {});

/** How a check read its input. */
export type CheckMode = "staged" | "range" | "stdin";

/** State of the guard index during a check. */
export type IndexState = "none" | "fresh" | "rebuilt";

/** What the text given to check() is. */
export type TextKind = "text" | "commit-msg" | "pr-body" | "command";

/** Never contains a block word or note text. */
export interface Finding {
  kind: FindingKind;
  path?: string;
  ref?: string;
  detail: string;
}

export interface CheckReport {
  /** Schema number of the report. Changes only when a field is removed or its meaning changes. */
  schema: number;
  /** False when a leak was found. The call still returns normally (engine exit code 2). */
  ok: boolean;
  mode: CheckMode;
  index: IndexState;
  findings: Finding[];
}

export interface ScanFinding {
  kind: string;
  severity: "low" | "medium" | "high" | (string & {});
  path: string;
  line?: number;
  commit?: string;
  context?: string;
  /** Redacted by the engine. */
  preview?: string;
  fix: string;
}

export interface ScanReport {
  schema: number;
  ok: boolean;
  /** Any of agent-files, staged, history, joined with "+". */
  mode: string;
  findings: ScanFinding[];
  files_scanned: number;
  revisions_scanned?: number;
  truncated?: boolean;
}

export interface CheckOptions {
  /** Check the staged changes. This is the default. */
  staged?: boolean;
  /** Check commits in base..head. */
  range?: string;
  /** Check this text instead of a diff. */
  text?: string;
  /** Text kind. Defaults to "text". */
  kind?: TextKind;
  cwd?: string;
}

export interface ScanOptions {
  cwd?: string;
  staged?: boolean;
  history?: boolean;
}

/** Thrown when no binary can be found for this platform. */
export class BinaryError extends Error {}

/** Thrown by check() and scan() when the engine reports a failure (exit code other than 0 or 2). */
export class CommandError extends Error {
  /** Engine exit code. */
  code: number;
}

/** Path of the binary that will run. Honors GITINCOGNITO_BIN. */
export function binaryPath(): string;
/** Run the binary and wait. A non-zero exit is returned, not thrown. */
export function run(args: string[], opts?: RunOptions): RunResult;
/** Leak guard. Resolves with the report; ok is false on a leak. Throws on a real error. */
export function check(opts?: CheckOptions): CheckReport;
/** Secret scan of agent files and extra paths. */
export function scan(paths?: string[], opts?: ScanOptions): ScanReport;
