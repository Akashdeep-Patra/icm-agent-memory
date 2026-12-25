import type { WebviewMessage } from '../src/shared/protocol';

export interface VsCodeApi {
  postMessage(message: unknown): void;
  getState(): unknown;
  setState(state: unknown): void;
}

declare function acquireVsCodeApi(): VsCodeApi;

let api: VsCodeApi | undefined;

export function getApi(): VsCodeApi {
  if (!api) api = acquireVsCodeApi();
  return api;
}

export function post(message: WebviewMessage): void {
  getApi().postMessage(message);
}
