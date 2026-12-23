"use client";
import { useState } from 'react';

export default function CopyCommand({ command }: { command: string }) {
  const [copied, setCopied] = useState(false);
  return (
    <div className="copy-cmd">
      <code>{command}</code>
      <button
        type="button"
        onClick={async () => {
          try { await navigator.clipboard.writeText(command); setCopied(true); setTimeout(() => setCopied(false), 2000); } catch { /* clipboard blocked: the command is selectable */ }
        }}
        aria-live="polite"
      >{copied ? 'Copied' : 'Copy'}</button>
    </div>
  );
}
