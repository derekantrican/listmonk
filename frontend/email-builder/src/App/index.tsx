import { Stack, useMediaQuery, useTheme } from '@mui/material';
import React from 'react';

import { TEditorConfiguration } from '../documents/editor/core';
import {
  NARROW_LAYOUT_QUERY, setDocument, setInspectorDrawerOpen, subscribeDocument, useInspectorDrawerOpen,
  useInspectorDrawerResizing, useInspectorDrawerWidth, useSamplesDrawerOpen,
} from '../documents/editor/EditorContext';
import { renderHtmlWithMeta } from '../utils';
import InspectorDrawer from './InspectorDrawer';
import TemplatePanel from './TemplatePanel';

export const DEFAULT_SOURCE: TEditorConfiguration = {
  "root": {
    "type": "EmailLayout",
    "data": {}
  }
}

function useDrawerTransition(cssProperty: 'margin-left' | 'margin-right', open: boolean) {
  const { transitions } = useTheme();
  return transitions.create(cssProperty, {
    easing: !open ? transitions.easing.sharp : transitions.easing.easeOut,
    duration: !open ? transitions.duration.leavingScreen : transitions.duration.enteringScreen,
  });
}

export interface AppProps {
  // Initial configuration to load. Optional.
  data?: TEditorConfiguration,
  // Callback for any change in document. Optional.
  onChange?: (json: TEditorConfiguration, html: String) => void,
  // Optional height for the Stack component.
  height?: string,
}

export default function App(props: AppProps) {
  const inspectorDrawerOpen = useInspectorDrawerOpen();
  const inspectorDrawerWidth = useInspectorDrawerWidth();
  const resizing = useInspectorDrawerResizing();
  const samplesDrawerOpen = useSamplesDrawerOpen();
  const narrow = useMediaQuery(NARROW_LAYOUT_QUERY, { noSsr: true });

  // On narrow screens the inspector overlays the canvas, so start with it closed
  // (and re-open it when the editor becomes wide again, e.g. leaving full screen).
  React.useEffect(() => {
    setInspectorDrawerOpen(!narrow);
  }, [narrow]);

  const marginLeftTransition = useDrawerTransition('margin-left', samplesDrawerOpen);
  const marginRightTransition = useDrawerTransition('margin-right', inspectorDrawerOpen);

  // Load the initial document once, during the first render so the canvas never shows
  // anything else. This must not run on later re-renders (e.g. while the side panel is
  // being resized), as each call replaces the document and fires the change listener.
  const initialized = React.useRef(false);
  if (!initialized.current) {
    initialized.current = true;
    setDocument(props.data ? props.data : DEFAULT_SOURCE);
  }

  // Keep the latest callback in a ref so the single subscription below always calls it.
  const onChangeRef = React.useRef(props.onChange);
  onChangeRef.current = props.onChange;

  // Subscribe to document changes exactly once per mount. Subscribing in the render body
  // added a new listener on every re-render, so each keystroke re-rendered the full
  // email HTML once per accumulated listener.
  React.useEffect(() => {
    return subscribeDocument((document) => {
      const onChange = onChangeRef.current;
      if (!onChange) {
        return;
      }
      onChange(
        document,
        renderHtmlWithMeta(document, { rootBlockId: 'root', outlook: Boolean(document.root?.data?.outlook) })
      );
    });
  }, []);

  return (
    <>
      <InspectorDrawer />

      <Stack
        sx={{
          marginRight: inspectorDrawerOpen && !narrow ? `${inspectorDrawerWidth}px` : 0,
          transition: resizing ? 'none' : [marginLeftTransition, marginRightTransition].join(', '),
          height: props.height ? props.height : 'auto',
        }}
      >
        <TemplatePanel />
      </Stack>
    </>
  );
}
