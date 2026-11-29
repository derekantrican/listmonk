import React from 'react';

import { PrintOutlined } from '@mui/icons-material';
import { IconButton, Tooltip } from '@mui/material';

import { useDocument } from '../../documents/editor/EditorContext';
import { renderHtmlWithMeta } from '../../utils';

// Keep background colors/images in the printout (browsers drop them by default).
const PRINT_STYLES = '<style>@media print { * { -webkit-print-color-adjust: exact !important; print-color-adjust: exact !important; } }</style>';

function waitForImages(doc: Document): Promise<void> {
  const pending = Array.from(doc.images)
    .filter((img) => !img.complete)
    .map((img) => new Promise<void>((resolve) => {
      img.addEventListener('load', () => resolve(), { once: true });
      img.addEventListener('error', () => resolve(), { once: true });
    }));
  // Don't hang forever on a slow/broken image.
  const timeout = new Promise<void>((resolve) => setTimeout(resolve, 5000));
  return Promise.race([Promise.all(pending).then(() => undefined), timeout]);
}

export default function PrintHtml() {
  const document = useDocument();

  const handlePrint = async () => {
    const html = renderHtmlWithMeta(document, { rootBlockId: 'root' });

    // Render into a hidden iframe so only the campaign (not the editor UI) is printed.
    const frame = window.document.createElement('iframe');
    frame.setAttribute('aria-hidden', 'true');
    Object.assign(frame.style, { position: 'fixed', right: '0', bottom: '0', width: '0', height: '0', border: '0' });
    window.document.body.appendChild(frame);

    const frameDoc = frame.contentDocument;
    const frameWin = frame.contentWindow;
    if (!frameDoc || !frameWin) {
      frame.remove();
      return;
    }

    frameDoc.open();
    frameDoc.write(html.replace(/<\/head>/i, `${PRINT_STYLES}</head>`));
    frameDoc.close();

    await waitForImages(frameDoc);

    const cleanup = () => setTimeout(() => frame.remove(), 0);
    frameWin.addEventListener('afterprint', cleanup, { once: true });
    frameWin.focus();
    frameWin.print();
    // Fallback for browsers that don't fire afterprint (print() blocks until the dialog closes in most).
    setTimeout(() => frame.isConnected && frame.remove(), 60000);
  };

  return (
    <Tooltip title="Print">
      <IconButton size="small" onClick={handlePrint} sx={{ ml: 1 }}>
        <PrintOutlined fontSize="small" />
      </IconButton>
    </Tooltip>
  );
}
