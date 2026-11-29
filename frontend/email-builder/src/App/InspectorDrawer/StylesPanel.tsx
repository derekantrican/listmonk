import React from 'react';

import { setDocument, useDocument, useDocumentVersion } from '../../documents/editor/EditorContext';

import EmailLayoutSidebarPanel from './ConfigurationPanel/input-panels/EmailLayoutSidebarPanel';

export default function StylesPanel() {
  const block = useDocument().root;
  // The inputs only read their initial value, so remount them when the whole document is
  // replaced (eg: listmonk loads the saved campaign just after the editor first renders).
  const documentVersion = useDocumentVersion();
  if (!block) {
    return <p>Block not found</p>;
  }

  const { data, type } = block;
  if (type !== 'EmailLayout') {
    throw new Error('Expected "root" element to be of type EmailLayout');
  }

  return <EmailLayoutSidebarPanel key={`root-${documentVersion}`} data={data} setData={(data) => setDocument({ root: { type, data } })} />;
}
