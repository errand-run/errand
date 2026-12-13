export class ServeError extends Error {}

export interface Probe { http: string; field?: string; port?: string }
export function http( path: string, options?: { field?: string; port?: string } ): Probe;

export type Layer = { type: string; [ key: string ]: unknown };
export type PortSpec = string | number | null | [ number | null, number | null ];

export interface ServeOptions {
  on?: string | Layer[];
  vars?: Record<string, string | number>;
  cwd?: string;
  gpus?: number | string; gpu_ram?: string; ram?: string; cpus?: number | string;
  exclusive?: boolean;
  ports?: PortSpec | Record<string, PortSpec>;
  others?: boolean;
  busy?: string | Probe; ready?: string | Probe;
  idle?: string | number; grace?: string | number; keep?: string | number;
  label?: string;
  version?: string | number; version_of?: string[];
  listen?: string; always?: boolean; hold_end?: string | number;
}

export interface Said {
  id: string; label: string; config: string; url: string; urls: Record<string, string>; ports: Record<string, number>;
  until: number; again_in: number; state: string; why?: string; host: string; on?: string; address: string;
}

export class Server {
  readonly request: Record<string, unknown>;
  ask(): Promise<Said>;
  port( name?: string ): Promise<number>;
  url( path?: string, port?: string ): Promise<string>;
  call<T>( fn: ( url: string ) => Promise<T> | T, path?: string, port?: string ): Promise<T>;
  state(): Promise<string>;
  wait(): Promise<Server>;
  stop(): Promise<void>;
  release( options?: { now?: boolean } ): Promise<void>;
}

export function serve( command: string[], options?: ServeOptions ): Server;

export interface ChanItem { value: string | null; fields: Record<string, ChanItem[]> }
export interface ChanRecord extends ChanItem { name: string; tag: string | null }
export interface ChanRaw { raw: string }
export const chan: {
  parse( text: string ): Array<ChanRecord | ChanRaw>;
  encode( records: Array<ChanRecord | ChanRaw> ): string;
  Parser: new () => { feed( line: string ): Array<ChanRecord | ChanRaw>; flush(): ChanRecord[] };
  item( value?: string | null, fields?: Record<string, unknown> ): ChanItem;
  COLUMN: number;
  /** drawing: `medium` "text" ( ANSI and OSC 8 with `opts.color`, `opts.links` ) or "html" ( a `<div class=\"chan\">`, styled by `chan.CSS` ) */
  renderRecords( records: Array<ChanRecord | ChanRaw>, medium?: "text" | "html", opts?: Record<string, unknown> ): string;
  renderText( text: string, medium?: "text" | "html", opts?: Record<string, unknown> ): string;
  renderStream( lines: Iterable<string>, write: ( s: string ) => void, medium?: "text" | "html", opts?: Record<string, unknown> ): void;
  CSS: string;
};
