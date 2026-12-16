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

export interface Finding {
  kind: string;
  path?: string;
  ref?: string;
  detail: string;
}

export interface CheckReport {
  schema: number;
  ok: boolean;
  mode: string;
  index: string;
  findings: Finding[];
}

export interface ScanFinding {
  kind: string;
  severity: string;
  path: string;
  line?: number;
  commit?: string;
  context?: string;
  preview?: string;
  fix: string;
}

export interface ScanReport {
  schema: number;
  ok: boolean;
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
  /** Text kind: text, commit-msg, pr-body or command. */
  kind?: string;
  cwd?: string;
}

export interface ScanOptions {
  cwd?: string;
  staged?: boolean;
  history?: boolean;
}

export class BinaryError extends Error {}

/** Path of the binary that will run. Honors GITINCOGNITO_BIN. */
export function binaryPath(): string;
/** Run the binary and wait. A non-zero exit is returned, not thrown. */
export function run(args: string[], opts?: RunOptions): RunResult;
/** Leak guard. Resolves with the report; ok is false on a leak. Throws on a real error. */
export function check(opts?: CheckOptions): CheckReport;
/** Secret scan of agent files and extra paths. */
export function scan(paths?: string[], opts?: ScanOptions): ScanReport;
