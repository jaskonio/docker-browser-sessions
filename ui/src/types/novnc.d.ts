declare module '@novnc/novnc' {
  export default class RFB extends EventTarget {
    constructor(target: Element, url: string, options?: {
      credentials?: { username?: string; password?: string; target?: string };
      shared?: boolean;
      repeaterID?: string;
    });
    scaleViewport: boolean;
    resizeSession: boolean;
    viewOnly: boolean;
    qualityLevel: number;
    compressionLevel: number;
    disconnect(): void;
  }
}
