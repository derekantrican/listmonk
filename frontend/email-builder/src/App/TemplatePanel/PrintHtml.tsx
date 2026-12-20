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
  TextField,
  Tooltip,
  Typography,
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

// Used as the `@page` margin, which browsers apply when their own Margins setting is "Default".
const MARGINS = [
  { value: 'none', label: 'None', inches: 0 },
  { value: 'narrow', label: 'Narrow (0.25 in)', inches: 0.25 },
  { value: 'normal', label: 'Normal (0.5 in)', inches: 0.5 },
  { value: 'wide', label: 'Wide (1 in)', inches: 1 },
] as const;
type Margin = (typeof MARGINS)[number]['value'];

// Applied with CSS `zoom`; it multiplies with the browser's own Scale setting.
const SCALES = [100, 90, 80, 70, 60] as const;
type Scale = (typeof SCALES)[number];

// Blank space at the top of the first page, in inches from the paper's top edge, so a mail
// service can print the recipient's address there. Stannp prints it (on a white "clear zone")
// over the top-left of page one, in line with a window envelope. Its exact size isn't documented,
// so the preset is a starting point to check against a test render.
const MAX_ADDRESS_SPACE = 6;
const SUGGESTED_ADDRESS_SPACE = 3.5;

type PrintOptions = { hideFooter: boolean; imageSize: ImageSize; margin: Margin; scale: Scale; addressSpace: number };
const DEFAULT_OPTIONS: PrintOptions = { hideFooter: true, imageSize: 'half', margin: 'none', scale: 100, addressSpace: 0 };

function clampAddressSpace(v: unknown): number {
  const n = Number(v);
  if (!Number.isFinite(n) || n <= 0) {
    return 0;
  }
  return Math.min(n, MAX_ADDRESS_SPACE);
}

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
      margin: MARGINS.some((m) => m.value === saved.margin) ? saved.margin : DEFAULT_OPTIONS.margin,
      scale: SCALES.includes(saved.scale) ? saved.scale : DEFAULT_OPTIONS.scale,
      addressSpace: clampAddressSpace(saved.addressSpace),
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

function printStyles(imageVh: number, margin: string, scale: number): string {
  return `<style>@page { margin: ${margin}; }
@media print {
  html { zoom: ${scale / 100}; }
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
  const marginIn = MARGINS.find((m) => m.value === options.margin)?.inches ?? 0;
  html = html.replace(/<\/head>/i, `${printStyles(vh, `${marginIn}in`, options.scale)}</head>`);

  // The page margin already leaves part of the space. The rest is a white spacer at the start
  // of the body: it only pushes down the first page. It sits inside the zoomed <html>, so its
  // height is divided by the zoom to come out at the real size on paper.
  const spacerIn = Math.max(0, clampAddressSpace(options.addressSpace) - marginIn) / (options.scale / 100);
  if (spacerIn > 0) {
    const spacer = `<div aria-hidden="true" style="display:block;height:${spacerIn.toFixed(3)}in;margin:0;padding:0;background:#fff;"></div>`;
    html = /<body[^>]*>/i.test(html) ? html.replace(/<body[^>]*>/i, (m) => `${m}${spacer}`) : `${spacer}${html}`;
  }
  return html;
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
  // The field's raw text, so partial input like "2." isn't rewritten while typing.
  const [addressSpaceText, setAddressSpaceText] = useState(() => String(options.addressSpace));

  const setAddressSpace = (text: string) => {
    setAddressSpaceText(text);
    setOptions((o) => ({ ...o, addressSpace: clampAddressSpace(text) }));
  };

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
            <FormControl fullWidth size="small">
              <InputLabel id="print-margin">Margins</InputLabel>
              <Select
                labelId="print-margin"
                label="Margins"
                value={options.margin}
                onChange={(e) => setOptions({ ...options, margin: e.target.value as Margin })}
              >
                {MARGINS.map((m) => (
                  <MenuItem key={m.value} value={m.value}>
                    {m.label}
                  </MenuItem>
                ))}
              </Select>
            </FormControl>
            <FormControl fullWidth size="small">
              <InputLabel id="print-scale">Scale</InputLabel>
              <Select
                labelId="print-scale"
                label="Scale"
                value={options.scale}
                onChange={(e) => setOptions({ ...options, scale: Number(e.target.value) as Scale })}
              >
                {SCALES.map((s) => (
                  <MenuItem key={s} value={s}>
                    {s}%
                  </MenuItem>
                ))}
              </Select>
            </FormControl>
            <TextField
              fullWidth
              size="small"
              type="number"
              label="Space for mailing address (inches)"
              value={addressSpaceText}
              onChange={(e) => setAddressSpace(e.target.value)}
              inputProps={{ min: 0, max: MAX_ADDRESS_SPACE, step: 0.25 }}
              helperText={
                <>
                  Blank space at the top of the first page, from the paper's edge, for an address stamped by a mail
                  service. Stannp covers the top-left of page one; check a test render to fine-tune:{' '}
                  <Button
                    size="small"
                    sx={{ minWidth: 0, p: 0, verticalAlign: 'baseline', textTransform: 'none' }}
                    onClick={() => setAddressSpace(String(SUGGESTED_ADDRESS_SPACE))}
                  >
                    use {SUGGESTED_ADDRESS_SPACE} in
                  </Button>
                  .
                </>
              }
            />
            <Typography variant="caption" color="text.secondary">
              Leave the browser's own Margins on "Default" and Scale at 100% so these settings apply.
            </Typography>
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
