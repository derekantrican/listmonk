import React, { useState } from 'react';

import { PrintOutlined } from '@mui/icons-material';
import {
  Button,
  Checkbox,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControl,
  FormControlLabel,
  InputLabel,
  MenuItem,
  Select,
  Stack,
  IconButton,
  Tooltip,
} from '@mui/material';

import { TEditorConfiguration } from '../../documents/editor/core';
import { useDocument } from '../../documents/editor/EditorContext';
import { renderHtmlWithMeta } from '../../utils';

const STORAGE_KEY = 'listmonk.visualEditor.printOptions';

// Max printed image height, as a share of the page height (`vh` is the page box when printing).
const IMAGE_SIZES = [
  { value: 'full', label: 'Fit on one page', vh: 95 },
  { value: 'half', label: 'Half a page', vh: 50 },
  { value: 'third', label: 'A third of a page', vh: 33 },
  { value: 'quarter', label: 'A quarter of a page', vh: 25 },
] as const;
type ImageSize = (typeof IMAGE_SIZES)[number]['value'];

type PrintOptions = { hideFooter: boolean; imageSize: ImageSize };
const DEFAULT_OPTIONS: PrintOptions = { hideFooter: true, imageSize: 'half' };

// Template tags that only mean something in a sent email (unsubscribe/view-in-browser links,
// tracking pixel, i18n strings). Blocks containing them are the email footer.
const FOOTER_MARKERS = /\{\{\s*(UnsubscribeURL|MessageURL|ManageURL|OptinURL|TrackView|L\.T\b)/;
const TEMPLATE_TAG = /\{\{[^}]*\}\}/g;

function loadOptions(): PrintOptions {
  try {
    const saved = JSON.parse(localStorage.getItem(STORAGE_KEY) || '{}');
    return {
      hideFooter: typeof saved.hideFooter === 'boolean' ? saved.hideFooter : DEFAULT_OPTIONS.hideFooter,
      imageSize: IMAGE_SIZES.some((s) => s.value === saved.imageSize) ? saved.imageSize : DEFAULT_OPTIONS.imageSize,
    };
  } catch {
    return DEFAULT_OPTIONS;
  }
}

// Drop the given block ids from every `childrenIds` list, at whatever depth a block type keeps them.
function pruneChildren(value: unknown, removed: Set<string>): unknown {
  if (Array.isArray(value)) {
    return value.map((v) => pruneChildren(v, removed));
  }
  if (value && typeof value === 'object') {
    return Object.fromEntries(
      Object.entries(value).map(([k, v]) => [
        k,
        k === 'childrenIds' && Array.isArray(v) ? v.filter((id) => !removed.has(id)) : pruneChildren(v, removed),
      ])
    );
  }
  return value;
}

function withoutFooter(document: TEditorConfiguration): TEditorConfiguration {
  const removed = new Set(
    Object.entries(document)
      .filter(([id, block]) => id !== 'root' && FOOTER_MARKERS.test(JSON.stringify(block?.data ?? {})))
      .map(([id]) => id)
  );
  const kept = Object.fromEntries(Object.entries(document).filter(([id]) => !removed.has(id)));
  return pruneChildren(kept, removed) as TEditorConfiguration;
}

function printStyles(imageVh: number): string {
  return `<style>@media print {
  * { -webkit-print-color-adjust: exact !important; print-color-adjust: exact !important; }
  img { max-width: 100% !important; max-height: ${imageVh}vh !important; width: auto !important; height: auto !important; object-fit: contain; }
}</style>`;
}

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

export function buildPrintHtml(document: TEditorConfiguration, options: PrintOptions): string {
  let html = renderHtmlWithMeta(options.hideFooter ? withoutFooter(document) : document, { rootBlockId: 'root' });
  if (options.hideFooter) {
    // Any other template tags left in the body would print literally.
    html = html.replace(TEMPLATE_TAG, '');
  }
  const vh = IMAGE_SIZES.find((s) => s.value === options.imageSize)?.vh ?? 95;
  return html.replace(/<\/head>/i, `${printStyles(vh)}</head>`);
}

async function printHtml(html: string) {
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
  frameDoc.write(html);
  frameDoc.close();

  await waitForImages(frameDoc);

  frameWin.addEventListener('afterprint', () => setTimeout(() => frame.remove(), 0), { once: true });
  frameWin.focus();
  frameWin.print();
  // Fallback for browsers that don't fire afterprint.
  setTimeout(() => frame.isConnected && frame.remove(), 60000);
}

export default function PrintHtml() {
  const document = useDocument();
  const [open, setOpen] = useState(false);
  const [options, setOptions] = useState<PrintOptions>(loadOptions);

  const handlePrint = () => {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(options));
    setOpen(false);
    printHtml(buildPrintHtml(document, options));
  };

  return (
    <>
      <Tooltip title="Print">
        <IconButton size="small" onClick={() => setOpen(true)} sx={{ ml: 1 }}>
          <PrintOutlined fontSize="small" />
        </IconButton>
      </Tooltip>
      <Dialog open={open} onClose={() => setOpen(false)} maxWidth="xs" fullWidth>
        <DialogTitle>Print</DialogTitle>
        <DialogContent>
          <Stack spacing={3} pt={1}>
            <FormControlLabel
              control={
                <Checkbox
                  checked={options.hideFooter}
                  onChange={(e) => setOptions({ ...options, hideFooter: e.target.checked })}
                />
              }
              label="Hide footer and template tags (unsubscribe link, etc.)"
            />
            <FormControl fullWidth size="small">
              <InputLabel id="print-image-size">Max image height</InputLabel>
              <Select
                labelId="print-image-size"
                label="Max image height"
                value={options.imageSize}
                onChange={(e) => setOptions({ ...options, imageSize: e.target.value as ImageSize })}
              >
                {IMAGE_SIZES.map((s) => (
                  <MenuItem key={s.value} value={s.value}>
                    {s.label}
                  </MenuItem>
                ))}
              </Select>
            </FormControl>
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setOpen(false)}>Cancel</Button>
          <Button variant="contained" onClick={handlePrint} startIcon={<PrintOutlined />}>
            Print
          </Button>
        </DialogActions>
      </Dialog>
    </>
  );
}
