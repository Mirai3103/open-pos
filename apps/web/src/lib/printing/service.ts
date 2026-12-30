import { BrowserPrintTransport } from "./transports/browser-print";
import type { PrintDocument, PrintPaperSize, PrintTransport } from "./types";

export interface PrintService {
  print(doc: PrintDocument, paper?: PrintPaperSize): Promise<void>;
  printBatch(docs: readonly PrintDocument[], paper?: PrintPaperSize): Promise<void>;
  registerTransport(transport: PrintTransport): void;
  setActiveTransport(id: string): void;
  getActiveTransport(): PrintTransport;
  listTransports(): readonly PrintTransport[];
}

/**
 * Create a decoupled print service managing swappable {@link PrintTransport} instances.
 */
export function createPrintService(
  initialTransport: PrintTransport = new BrowserPrintTransport(),
): PrintService {
  const transports = new Map<string, PrintTransport>([[initialTransport.id, initialTransport]]);
  let activeTransportId = initialTransport.id;

  const getActiveTransport = (): PrintTransport => {
    const active = transports.get(activeTransportId);
    if (!active) {
      throw new Error(`Active print transport "${activeTransportId}" is not registered.`);
    }
    return active;
  };

  return {
    async print(doc: PrintDocument, paper: PrintPaperSize = doc.defaultPaper): Promise<void> {
      const transport = getActiveTransport();
      if (!transport.supportedPapers.includes(paper)) {
        throw new Error(
          `Khổ giấy "${paper}" không được hỗ trợ bởi phương thức in "${transport.id}".`,
        );
      }
      await transport.print(doc, { paper });
    },

    async printBatch(docs: readonly PrintDocument[], paper?: PrintPaperSize): Promise<void> {
      if (docs.length === 0) {
        return;
      }
      const targetPaper = paper ?? docs[0]!.defaultPaper;
      const transport = getActiveTransport();
      if (!transport.supportedPapers.includes(targetPaper)) {
        throw new Error(
          `Khổ giấy "${targetPaper}" không được hỗ trợ bởi phương thức in "${transport.id}".`,
        );
      }
      await transport.printBatch(docs, { paper: targetPaper });
    },

    registerTransport(transport: PrintTransport): void {
      transports.set(transport.id, transport);
    },

    setActiveTransport(id: string): void {
      if (!transports.has(id)) {
        throw new Error(`Print transport "${id}" is not registered.`);
      }
      activeTransportId = id;
    },

    getActiveTransport,

    listTransports(): readonly PrintTransport[] {
      return Array.from(transports.values());
    },
  };
}

/** Shared application print service singleton backed by {@link BrowserPrintTransport}. */
export const printService: PrintService = createPrintService();
